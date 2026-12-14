package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-go/internal/agent"
	"agent-go/internal/model"
	"agent-go/internal/session"
	"agent-go/internal/tool"
)

func TestHTTPRoundTrip(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []agent.Message
			Tools    []tool.Schema
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Tools) != 3 || len(req.Messages) < 2 || r.Header.Get("Authorization") != "Bearer test-only" {
			t.Error("bad request")
			w.WriteHeader(400)
			return
		}
		last := req.Messages[len(req.Messages)-1]
		if last.Role == "user" {
			w.Write([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"reasoning_content":"private","tool_calls":[{"id":"c1","type":"function","function":{"name":"calculator","arguments":"{\"expression\":\"2+3\"}"}}]}}]}`))
			return
		}
		if last.CallID != "c1" || last.Content != "5" {
			t.Error(last)
		}
		w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"答案是5"}}]}`))
	}))
	defer upstream.Close()
	client := model.Client{HTTP: upstream.Client(), Endpoint: upstream.URL, Key: "test-only", Name: "fake"}
	m, err := session.Open(":memory:", agent.Runtime{Model: client, Tools: tool.Default(), MaxSteps: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	h := handler(m, "fake")
	for _, tc := range []struct {
		method, body string
		code         int
	}{{"POST", "{}", 400}, {"POST", `{"message":"2+3"}`, 200}, {"GET", "", 200}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, "/api/sessions/test", strings.NewReader(tc.body)))
		if w.Code != tc.code || w.Code == 200 && (!strings.Contains(w.Body.String(), "答案是5") || strings.Contains(w.Body.String(), "private")) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestSessionEndpoints(t *testing.T) {
	m, err := session.Open(":memory:", agent.Runtime{Model: fixedReply{}, Tools: tool.Default(), MaxSteps: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	h := handler(m, "test")
	post := func(path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/sessions/"+path, nil))
		if w.Code != want {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w
	}
	post("empty/fork", 404)
	post("a/cancel/old", 409)
	if _, err = m.Chat(t.Context(), "a", "待办 test"); err != nil {
		t.Fatal(err)
	}
	var reply struct{ ID string }
	if err = json.Unmarshal(post("a/fork", 200).Body.Bytes(), &reply); err != nil || !validID.MatchString(reply.ID) {
		t.Fatal(reply, err)
	}
}

type fixedReply struct{}

func (fixedReply) Complete(context.Context, []agent.Message, []tool.Schema) (agent.Message, error) {
	return agent.Message{Role: "assistant", Content: "ok"}, nil
}
