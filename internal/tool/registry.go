package tool

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type Definition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}
type Schema struct {
	Type     string     `json:"type"`
	Function Definition `json:"function"`
}
type Handler func(args map[string]string, todos *[]string) (string, error)
type Registry struct {
	schemas  []Schema
	handlers map[string]Handler
}

func (r *Registry) Schemas() []Schema { return r.schemas }

func (r *Registry) Register(name, description, parameters string, run Handler) {
	if r.handlers == nil {
		r.handlers = make(map[string]Handler)
	}
	if _, ok := r.handlers[name]; ok || !json.Valid([]byte(parameters)) || run == nil {
		panic("invalid tool registration: " + name)
	}
	r.handlers[name] = run
	r.schemas = append(r.schemas, Schema{"function", Definition{name, description, json.RawMessage(parameters)}})
}

func (r *Registry) Execute(name, raw string, todos *[]string) (string, error) {
	run, ok := r.handlers[name]
	if !ok {
		return "", errors.New("unknown tool")
	}
	var args map[string]string
	if json.Unmarshal([]byte(raw), &args) != nil || args == nil {
		return "", errors.New("expected JSON object with string values")
	}
	for k, v := range args {
		args[k] = strings.TrimSpace(v)
		if args[k] == "" {
			return "", errors.New("empty argument")
		}
	}
	return run(args, todos)
}

func Default() *Registry {
	r := new(Registry)
	r.Register("calculator", "计算四则运算，支持括号和小数", `{"type":"object","properties":{"expression":{"type":"string"}},"required":["expression"],"additionalProperties":false}`, func(a map[string]string, _ *[]string) (string, error) {
		if len(a) != 1 || a["expression"] == "" {
			return "", errors.New("expected expression")
		}
		v, err := calculate(a["expression"])
		if err != nil {
			return "", err
		}
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	})
	r.Register("search", "检索本地模拟知识库，支持 Go、SQLite、Agent，不提供实时信息", `{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`, func(a map[string]string, _ *[]string) (string, error) {
		if len(a) != 1 || a["query"] == "" {
			return "", errors.New("expected query")
		}
		for _, entry := range []string{"SQLite 是嵌入式关系数据库。", "Go 使用 goroutine 执行并发任务。", "Agent 可以根据工具结果决定下一步操作。"} {
			if strings.Contains(strings.ToLower(a["query"]), strings.ToLower(strings.Fields(entry)[0])) {
				return "[模拟搜索] " + entry, nil
			}
		}
		return "[模拟搜索] 未找到相关资料", nil
	})
	r.Register("todo", "当前会话待办。add 需要 text，list 仅传 action。", `{"type":"object","properties":{"action":{"type":"string","enum":["add","list"]},"text":{"type":"string","maxLength":160}},"required":["action"],"additionalProperties":false}`, todo)
	return r
}

func todo(a map[string]string, todos *[]string) (string, error) {
	switch a["action"] {
	case "add":
		text := a["text"]
		if len(a) != 2 || text == "" || len([]rune(text)) > 160 {
			return "", errors.New("expected text of 1-160 characters")
		}
		if len(*todos) >= 30 {
			return "", errors.New("todo list full")
		}
		*todos = append(*todos, text)
		return fmt.Sprintf("已添加第 %d 项：%s", len(*todos), text), nil
	case "list":
		if len(a) == 1 {
			data, _ := json.Marshal(append([]string{}, *todos...))
			return string(data), nil
		}
	}
	return "", errors.New("expected add with text or list without text")
}
