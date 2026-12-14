package model

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUpstreamErrors(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
	}{
		{401, "secret body"}, {200, "{"}, {200, `{"choices":[]}`},
		{200, `{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"partial"}}]}`},
		{200, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant"}}]}`},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.code); w.Write([]byte(tc.body)) }))
		c := Client{Endpoint: s.URL, HTTP: s.Client()}
		_, err := c.Complete(t.Context(), nil, nil)
		s.Close()
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal(err)
		}
	}
}
func TestExpiredDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	c := Client{Endpoint: "http://127.0.0.1", HTTP: http.DefaultClient}
	if _, err := c.Complete(ctx, nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
