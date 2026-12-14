package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"agent-go/internal/tool"
)

type script func([]Message) Message

func (s script) Complete(_ context.Context, m []Message, _ []tool.Schema) (Message, error) {
	return s(m), nil
}

func TestLoop(t *testing.T) {
	step := 0
	model := script(func(m []Message) Message {
		step++
		last := m[len(m)-1]
		switch step {
		case 1:
			return Message{Role: "assistant", Calls: []Call{
				{"a", "function", Function{"todo", `{"action":"add","text":"tea"}`}},
				{"b", "function", Function{"todo", `{"action":"list"}`}},
			}}
		case 2:
			if last.Content != `["tea"]` || last.CallID != "b" || m[len(m)-2].CallID != "a" {
				t.Fatal(m)
			}
			return Message{Role: "assistant", Calls: []Call{{"c", "function", Function{"calculator", `{"expression":"1/0"}`}}}}
		default:
			if !strings.HasPrefix(last.Content, "Tool error:") {
				t.Fatal(last)
			}
			return Message{Role: "assistant", Content: "不能除以零"}
		}
	})
	turn, err := (Runtime{model, tool.Default(), 3}).Run(t.Context(), "a", nil, "test", new([]string))
	if err != nil || len(turn) != 7 || step != 3 {
		t.Fatal(turn, err)
	}
}

func TestInvalidAndLimit(t *testing.T) {
	c := Call{"a", "function", Function{"search", `{"query":"go"}`}}
	for _, tc := range []struct {
		calls []Call
		want  error
	}{{nil, ErrInvalid}, {[]Call{c, c}, ErrInvalid}, {[]Call{c}, ErrLimit}} {
		model := script(func([]Message) Message { return Message{Role: "assistant", Calls: tc.calls} })
		_, err := (Runtime{model, tool.Default(), 2}).Run(t.Context(), "a", nil, "test", new([]string))
		if !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
	}
}
func TestMemory(t *testing.T) {
	var h []Turn
	for range 10 {
		h = append(h, Turn{{Role: "user", Content: "记住红色"}, {Role: "assistant", Calls: []Call{{ID: "x"}}}, {Role: "tool", CallID: "x", Content: "secret result"}, {Role: "assistant", Content: "好的"}})
	}
	m, err := recall(h, "颜色").messages(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 26 || !strings.Contains(m[1].Content, "红色") || strings.Contains(m[1].Content, "secret result") {
		t.Fatal(m)
	}
	for i := 2; i < len(m); i += 4 {
		if m[i+1].Calls[0].ID != m[i+2].CallID {
			t.Fatal("split pair")
		}
	}
}
