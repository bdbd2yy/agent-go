// Package model adapts a non-streaming Chat Completions endpoint to agent.Model.
package model

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"agent-go/internal/agent"
	"agent-go/internal/tool"
)

type Client struct {
	Endpoint, Key, Name string
	HTTP                *http.Client
}

func (c Client) Complete(ctx context.Context, messages []agent.Message, tools []tool.Schema) (agent.Message, error) {
	var zero agent.Message
	data, err := json.Marshal(map[string]any{"model": c.Name, "messages": messages, "tools": tools, "tool_choice": "auto"})
	if err != nil {
		return zero, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(data))
	if err != nil {
		return zero, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		return zero, errors.New("model request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return zero, fmt.Errorf("model HTTP %d", resp.StatusCode)
	}
	var body struct {
		Choices []struct {
			Message struct {
				agent.Message
				Reasoning string `json:"reasoning_content"`
			}
			Finish string `json:"finish_reason"`
		}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || len(raw) >= 1<<20 || json.Unmarshal(raw, &body) != nil || len(body.Choices) == 0 {
		return zero, agent.ErrInvalid
	}
	choice := body.Choices[0]
	if choice.Finish != "stop" && choice.Finish != "tool_calls" || (choice.Finish == "tool_calls") != (len(choice.Message.Calls) > 0) {
		return zero, agent.ErrInvalid
	}
	// 可选推理字段只记录长度，不持久化原文。
	if choice.Message.Reasoning != "" {
		slog.Debug("model reasoning", "bytes", len(choice.Message.Reasoning))
	}
	return choice.Message.Message, nil
}
