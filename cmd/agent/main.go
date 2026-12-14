package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"agent-go/internal/agent"
	"agent-go/internal/session"
	"agent-go/internal/tool"
)

//go:embed web
var web embed.FS
var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func main() {
	llm, err := configuredModel()
	if err != nil {
		log.Fatal(err)
	}
	name := llm.Name
	path := os.Getenv("AGENT_DB")
	if path == "" {
		path = "live.db"
	}
	manager, err := session.Open(path, agent.Runtime{Model: llm, Tools: tool.Default(), MaxSteps: 8})
	if err != nil {
		log.Fatal(err)
	}
	defer manager.Close()
	addr := os.Getenv("AGENT_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	server := http.Server{Addr: addr, Handler: handler(manager, name), ReadTimeout: 10 * time.Second, WriteTimeout: 100 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("http://%s (%s)", addr, name)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func handler(m *session.Manager, name string) http.Handler {
	mux := http.NewServeMux()
	assets, _ := fs.Sub(web, "web")
	mux.Handle("GET /", http.FileServerFS(assets))
	mux.HandleFunc("GET /api/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validID.MatchString(id) {
			http.Error(w, "无效会话 ID", 400)
			return
		}
		state, active, err := m.Snapshot(r.Context(), id)
		if err != nil {
			http.Error(w, "读取失败", 500)
			return
		}
		writeJSON(w, map[string]any{"model": name, "turns": state.Turns, "todos": state.Todos, "active": active})
	})
	mux.HandleFunc("POST /api/sessions/{id}/fork", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validID.MatchString(id) {
			http.Error(w, "无效会话 ID", 400)
			return
		}
		target, err := m.Fork(r.Context(), id)
		switch {
		case errors.Is(err, session.ErrBusy):
			http.Error(w, "请等待当前轮结束", 409)
		case errors.Is(err, sql.ErrNoRows):
			http.Error(w, "会话不存在", 404)
		case err != nil:
			http.Error(w, "分叉失败", 500)
		default:
			writeJSON(w, map[string]string{"id": target})
		}
	})
	mux.HandleFunc("POST /api/sessions/{id}/cancel/{turn}", func(w http.ResponseWriter, r *http.Request) {
		if !m.Cancel(r.PathValue("id"), r.PathValue("turn")) {
			http.Error(w, "该轮次已结束", 409)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var input struct {
			Message string `json:"message"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		dec.DisallowUnknownFields()
		if !validID.MatchString(id) || dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || strings.TrimSpace(input.Message) == "" || len(input.Message) > 8000 {
			http.Error(w, "请检查会话 ID 和消息长度（最多 8000 字节）", 400)
			return
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 90*time.Second)
		defer cancel()
		turn, err := m.Chat(ctx, id, strings.TrimSpace(input.Message))
		switch {
		case errors.Is(err, session.ErrBusy):
			http.Error(w, "会话正忙或已更新，请刷新后重试", 409)
		case errors.Is(err, context.Canceled):
			http.Error(w, "本轮已停止", 409)
		case errors.Is(err, context.DeadlineExceeded):
			http.Error(w, "请求超时", 504)
		case errors.Is(err, agent.ErrBudget):
			http.Error(w, "本轮消息过长，请缩短输入或拆分任务", 413)
		case errors.Is(err, agent.ErrLimit):
			http.Error(w, "已达模型调用上限", 502)
		case err != nil:
			log.Printf("session %s: %v", id, err)
			http.Error(w, "本轮未完成，请检查服务日志", 502)
		default:
			writeJSON(w, turn)
		}
	})
	return http.NewCrossOriginProtection().Handler(mux)
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
