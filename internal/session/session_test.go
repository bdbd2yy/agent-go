package session

import (
	"context"
	"errors"
	"testing"

	"agent-go/internal/agent"
	"agent-go/internal/tool"
	"strconv"
	"strings"
)

func open(t *testing.T, path string, llm agent.Model) *Manager {
	t.Helper()
	m, err := Open(path, agent.Runtime{Model: llm, Tools: tool.Default(), MaxSteps: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}
func TestResume(t *testing.T) {
	path := t.TempDir() + "/s.db"
	m := open(t, path, fixture{})
	chat := func(id, input, want string) {
		t.Helper()
		turn, err := m.Chat(t.Context(), id, input)
		if err != nil || turn[len(turn)-1].Content != want {
			t.Fatal(turn, err)
		}
	}
	chat("a", "待办 带伞", "已添加第 1 项：带伞")
	chat("b", "待办", "[]")
	chat("a", "计算 6*7", "42")
	m.Close()
	m = open(t, path, fixture{})
	chat("a", "再除以 3", "14")
	chat("a", "待办", `["带伞"]`)
	chat("b", "上一句", "待办")
}

type blocked struct{ ready chan struct{} }

func (b blocked) Complete(ctx context.Context, msg []agent.Message, s []tool.Schema) (agent.Message, error) {
	if msg[len(msg)-1].Role == "tool" {
		close(b.ready)
		<-ctx.Done()
		return agent.Message{}, ctx.Err()
	}
	return fixture{}.Complete(ctx, msg, s)
}

func TestConflictAndRollback(t *testing.T) {
	b := blocked{make(chan struct{})}
	m := open(t, ":memory:", b)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := m.Chat(ctx, "a", "待办 私有"); done <- err }()
	select {
	case <-b.ready:
	case err := <-done:
		t.Fatal(err)
	}
	if _, err := m.Chat(ctx, "a", "hello"); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if _, err := m.Chat(ctx, "b", "hello"); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	state, _, err := m.Load(t.Context(), "a")
	if err != nil || len(state.Todos) != 0 || len(state.Turns) != 0 {
		t.Fatal(state, err)
	}
	if _, err := m.Chat(t.Context(), "a", "hello"); err != nil {
		t.Fatal(err)
	}
}

func TestRecallAfterRestart(t *testing.T) {
	path := t.TempDir() + "/s.db"
	m := open(t, path, fixture{})
	send := func(id, input string) string {
		t.Helper()
		turn, err := m.Chat(t.Context(), id, input)
		if err != nil {
			t.Fatal(err)
		}
		return turn[len(turn)-1].Content
	}
	send("a", "记录 项目代号是白鹭")
	for range 20 {
		send("a", "计算 1+2")
	}
	m.Close()
	m = open(t, path, fixture{})
	if got := send("a", "回忆 项目代号"); got != "项目代号是白鹭" {
		t.Fatal(got)
	}
	if got := send("b", "回忆 项目代号"); got != "当前上下文没有匹配记录" {
		t.Fatal(got)
	}
}

func TestActiveTurnCancellation(t *testing.T) {
	b := blocked{make(chan struct{})}
	m := open(t, ":memory:", b)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := m.Chat(ctx, "s", "待办 不应提交"); done <- err }()
	select {
	case <-b.ready:
	case err := <-done:
		t.Fatal(err)
	}
	state, active, err := m.Snapshot(ctx, "s")
	if err != nil || active == nil || active.Input != "待办 不应提交" || len(state.Todos) != 0 || len(state.Turns) != 0 {
		t.Fatal(state, active, err)
	}
	if _, err = m.Fork(ctx, "s"); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if m.Cancel("s", "previous") || m.Cancel("other", active.ID) {
		t.Fatal("cancelled wrong turn")
	}
	if !m.Cancel("s", active.ID) {
		t.Fatal("cancel failed")
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	state, active, err = m.Snapshot(ctx, "s")
	if err != nil || active != nil || len(state.Todos) != 0 || len(state.Turns) != 0 {
		t.Fatal(state, active, err)
	}
}

func TestForkCopiesCommittedState(t *testing.T) {
	ctx := t.Context()
	m := open(t, ":memory:", fixture{})
	if _, err := m.Chat(ctx, "s", "待办 原始"); err != nil {
		t.Fatal(err)
	}
	id, err := m.Fork(ctx, "s")
	if err != nil || id == "s" {
		t.Fatal(id, err)
	}
	if _, err = m.Chat(ctx, id, "待办 新增"); err != nil {
		t.Fatal(err)
	}
	original, _, err := m.Load(ctx, "s")
	if err != nil || len(original.Todos) != 1 || len(original.Turns) != 1 {
		t.Fatal(original, err)
	}
	fork, _, err := m.Load(ctx, id)
	if err != nil || len(fork.Todos) != 2 || len(fork.Turns) != 2 || fork.Todos[0] != "原始" || fork.Todos[1] != "新增" {
		t.Fatal(fork, err)
	}
}

// 固定测试数据只验证会话保存和回填，生产代码没有本地应答路径。
type fixture struct{}

func (fixture) Complete(_ context.Context, msg []agent.Message, _ []tool.Schema) (agent.Message, error) {
	last := msg[len(msg)-1]
	answer := agent.Message{Role: "assistant", Content: "ok"}
	if last.Role == "tool" {
		answer.Content = last.Content
		return answer, nil
	}
	call := func(name, args string) {
		answer.Content = ""
		answer.Calls = []agent.Call{{ID: "test", Type: "function", Function: agent.Function{Name: name, Arguments: args}}}
	}
	switch {
	case last.Content == "待办":
		call("todo", `{"action":"list"}`)
	case strings.HasPrefix(last.Content, "待办 "):
		call("todo", `{"action":"add","text":`+strconv.Quote(strings.TrimPrefix(last.Content, "待办 "))+`}`)
	case last.Content == "计算 6*7":
		call("calculator", `{"expression":"6*7"}`)
	case last.Content == "再除以 3":
		call("calculator", `{"expression":"`+msg[len(msg)-2].Content+`/3"}`)
	case last.Content == "上一句":
		for i := len(msg) - 2; i >= 0; i-- {
			if msg[i].Role == "user" {
				answer.Content = msg[i].Content
				break
			}
		}
	case last.Content == "回忆 项目代号":
		answer.Content = "当前上下文没有匹配记录"
		for _, m := range msg {
			if strings.Contains(m.Content, "项目代号是白鹭") {
				answer.Content = "项目代号是白鹭"
			}
		}
	}
	return answer, nil
}
