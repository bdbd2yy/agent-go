package session

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"

	"agent-go/internal/agent"
	_ "modernc.org/sqlite"
)

type State struct {
	Turns []agent.Turn `json:"turns"`
	Todos []string     `json:"todos"`
}

type Manager struct {
	db      *sql.DB
	runtime agent.Runtime
	mu      sync.Mutex
	running map[string]*ActiveTurn
}

var ErrBusy = errors.New("session busy or modified")

func Open(path string, runtime agent.Runtime) (*Manager, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY, version INTEGER NOT NULL, state TEXT NOT NULL)")
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Manager{db: db, runtime: runtime, running: make(map[string]*ActiveTurn)}, nil
}
func (m *Manager) Close() error { return m.db.Close() }

func (m *Manager) Load(ctx context.Context, id string) (State, int, error) {
	var raw string
	var version int
	err := m.db.QueryRowContext(ctx, "SELECT version,state FROM sessions WHERE id=?", id).Scan(&version, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return State{Turns: []agent.Turn{}, Todos: []string{}}, 0, nil
	}
	if err != nil {
		return State{}, 0, err
	}
	var state State
	err = json.Unmarshal([]byte(raw), &state)
	return state, version, err
}

// ActiveTurn 只在运行时存在，不把半轮对话混入可恢复的历史。
type ActiveTurn struct {
	ID     string `json:"id"`
	Input  string `json:"input"`
	cancel context.CancelFunc
}

func (m *Manager) Snapshot(ctx context.Context, id string) (State, *ActiveTurn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, _, err := m.Load(ctx, id)
	return state, m.running[id], err
}

// 轮次 ID 防止旧页面发来的停止请求误取消下一轮。
func (m *Manager) Cancel(id, turnID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.running[id]
	if task == nil || task.ID != turnID {
		return false
	}
	task.cancel()
	return true
}

// Fork 复制一次完整快照。使用新主键，后续写入互不影响。
func (m *Manager) Fork(ctx context.Context, id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running[id] != nil {
		return "", ErrBusy
	}
	target := rand.Text()
	res, err := m.db.ExecContext(ctx, "INSERT INTO sessions (id,version,state) SELECT ?,1,state FROM sessions WHERE id=?", target, id)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", sql.ErrNoRows
	}
	return target, nil
}

// 锁只覆盖登记、快照与提交，不覆盖推理或工具执行。
func (m *Manager) Chat(ctx context.Context, id, input string) (agent.Turn, error) {
	m.mu.Lock()
	if m.running[id] != nil {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m.running[id] = &ActiveTurn{ID: rand.Text(), Input: input, cancel: cancel}
	m.mu.Unlock()

	turn, data, version, err := m.run(ctx, id, input)
	m.mu.Lock()
	defer m.mu.Unlock()
	defer delete(m.running, id)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.commit(ctx, id, data, version); err != nil {
		return nil, err
	}
	return turn, nil
}

func (m *Manager) run(ctx context.Context, id, input string) (agent.Turn, []byte, int, error) {
	state, version, err := m.Load(ctx, id)
	if err != nil {
		return nil, nil, 0, err
	}
	turn, err := m.runtime.Run(ctx, id, state.Turns, input, &state.Todos)
	if err != nil {
		return nil, nil, 0, err
	}
	state.Turns = append(state.Turns, turn)
	data, err := json.Marshal(state)
	if err != nil {
		return nil, nil, 0, err
	}
	return turn, data, version, nil
}
func (m *Manager) commit(ctx context.Context, id string, data []byte, version int) error {
	var err error
	// 只提交完整轮次。版本条件防止另一进程悄悄覆盖本轮读取的状态。
	var res sql.Result
	if version == 0 {
		res, err = m.db.ExecContext(ctx, "INSERT INTO sessions VALUES(?,1,?) ON CONFLICT(id) DO NOTHING", id, string(data))
	} else {
		res, err = m.db.ExecContext(ctx, "UPDATE sessions SET version=version+1,state=? WHERE id=? AND version=?", string(data), id, version)
	}
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrBusy
	}
	return nil
}
