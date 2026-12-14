package tool

import (
	"strings"
	"testing"
)

func TestRegistry(t *testing.T) {
	r := Default()
	var todos []string
	for _, tc := range []struct{ name, args string }{
		{"unknown", "{}"}, {"todo", "null"}, {"todo", `{"action":"add"}`}, {"todo", `{"action":"add","text":" "}`}, {"todo", `{"action":"list","text":"extra"}`}, {"calculator", `{"expression":4}`}, {"search", "{"},
	} {
		if _, err := r.Execute(tc.name, tc.args, &todos); err == nil || len(todos) > 0 {
			t.Fatal(tc)
		}
	}
	if got, err := r.Execute("search", `{"query":"SQLite"}`, &todos); err != nil || !strings.Contains(got, "嵌入式") {
		t.Fatal(got, err)
	}
}
