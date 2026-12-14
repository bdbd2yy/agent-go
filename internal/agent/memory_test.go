package agent

import (
	"strings"
	"testing"

	"agent-go/internal/tool"
)

func TestRecallBeyondWindow(t *testing.T) {
	h := []Turn{
		{{Role: "user", Content: strings.Repeat("前", 180) + "项目代号是白鹭"}, {Role: "assistant", Content: "收到"}},
		{{Role: "user", Content: "无关内容"}, {Role: "assistant", Content: "项目代号是错误猜测"}},
	}
	for range 20 {
		h = append(h, Turn{{Role: "user", Content: "计算 1+2"}, {Role: "assistant", Content: "3"}})
	}
	model := script(func(m []Message) Message {
		if !strings.Contains(m[1].Content, "项目代号是白鹭") || strings.Contains(m[1].Content, "错误猜测") {
			t.Fatal("没召回早期用户原话，或混入模型猜测", m[1])
		}
		return Message{Role: "assistant", Content: "白鹭"}
	})
	if _, err := (Runtime{model, tool.Default(), 2}).Run(t.Context(), "a", h, "项目代号是什么？", new([]string)); err != nil {
		t.Fatal(err)
	}
}

func TestRelatedPrefersNewerAndCountsDistinctPairs(t *testing.T) {
	var h []Turn
	for _, text := range []string{"代号代号代号", "项目代号是红色", "项目代号改蓝色", "项目代号改绿色"} {
		h = append(h, Turn{{Role: "user", Content: text}})
	}
	hits := related(h, "项目代号")
	if len(hits) != 2 || hits[2] != "项目代号改蓝色" || hits[3] != "项目代号改绿色" {
		t.Fatal(hits)
	}
	if len(related(h, "天气")) > 0 {
		t.Fatal("unexpected match")
	}
}

func TestContextBudget(t *testing.T) {
	pair := Turn{
		{Role: "user", Content: "查询"},
		{Role: "assistant", Calls: []Call{{ID: "call"}}},
		{Role: "tool", CallID: "call", Content: strings.Repeat("a", 7000)},
		{Role: "assistant", Content: "ok"},
	}
	mem := memory{excerpt: strings.Repeat("b", 3000), recent: []Turn{pair, pair}}
	turn := Turn{{Role: "user", Content: "继续"}, {Role: "assistant", Calls: []Call{{ID: "current"}}}, {Role: "tool", CallID: "current", Content: strings.Repeat("c", 36000)}}
	got, err := mem.messages(turn)
	if err != nil || size(got) > maxMessageBytes || len(got) != 1+len(pair)+len(turn) || got[3].CallID != "call" || got[len(got)-1].CallID != "current" {
		t.Fatal(len(got), err)
	}
	if _, err := mem.messages(Turn{{Role: "user", Content: strings.Repeat("中", 16000)}}); err != ErrBudget {
		t.Fatal(err)
	}
}
