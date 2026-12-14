package agent

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"agent-go/internal/tool"
)

type Function struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}
type Call struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Function Function `json:"function"`
}
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Calls   []Call `json:"tool_calls,omitempty"`
	CallID  string `json:"tool_call_id,omitempty"`
}
type Turn []Message
type Model interface {
	Complete(context.Context, []Message, []tool.Schema) (Message, error)
}
type Runtime struct {
	Model    Model
	Tools    *tool.Registry
	MaxSteps int
}

var ErrLimit = errors.New("step limit reached")
var ErrInvalid = errors.New("invalid model response")

// Run 只处理本轮。todos 是会话管理器为本轮加载的私有副本。
func (r Runtime) Run(ctx context.Context, id string, history []Turn, input string, todos *[]string) (Turn, error) {
	mem := recall(history, input)
	turn := Turn{{Role: "user", Content: input}}
	for step := 1; step <= r.MaxSteps; step++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		messages, err := mem.messages(turn)
		if err != nil {
			return nil, err
		}
		reply, err := r.Model.Complete(ctx, messages, r.Tools.Schemas())
		if err != nil {
			return nil, err
		}
		if reply.Role != "assistant" || reply.CallID != "" || len(reply.Calls) > 8 || size([]Message{reply}) > 12000 {
			return nil, ErrInvalid
		}
		turn = append(turn, reply)
		if len(reply.Calls) == 0 {
			if strings.TrimSpace(reply.Content) == "" {
				return nil, ErrInvalid
			}
			return turn, nil
		}
		// 先检查整批关联 ID，避免在协议错误时执行部分工具。
		seen := map[string]bool{}
		for _, c := range reply.Calls {
			if c.Type != "function" || c.ID == "" || seen[c.ID] || c.Function.Name == "" {
				return nil, ErrInvalid
			}
			seen[c.ID] = true
		}
		if step == r.MaxSteps {
			break
		}
		for _, c := range reply.Calls {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			start := time.Now()
			result, err := r.Tools.Execute(c.Function.Name, c.Function.Arguments, todos)
			slog.Info("tool", "session", id, "step", step, "tool", c.Function.Name, "call", c.ID, "ok", err == nil, "duration", time.Since(start))
			if err != nil {
				result = "Tool error: " + err.Error()
			}
			turn = append(turn, Message{Role: "tool", CallID: c.ID, Content: result})
		}
	}
	return nil, ErrLimit
}
