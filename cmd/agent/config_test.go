package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	for _, key := range []string{"LLM_ENDPOINT", "LLM_MODEL", "LLM_API_KEY"} {
		t.Setenv(key, "")
	}
	if _, err := configuredModel(); err == nil {
		t.Fatal("started without model")
	}
	root := filepath.Join(dir, "agent-go")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "models.yaml")
	data := []byte("default_model: {provider: local, model: example}\nproviders:\n  local: {base_url: 'https://example.org/v1/', api_key: fixture}\n")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := configuredModel()
	if err != nil || c.Name != "example" || c.Endpoint != "https://example.org/v1/chat/completions" || c.Key != "fixture" {
		t.Fatal("file config mismatch", err)
	}
	t.Setenv("LLM_ENDPOINT", "http://127.0.0.1:8080/v1/chat/completions")
	if _, err = configuredModel(); err == nil {
		t.Fatal("accepted incomplete override")
	}
	t.Setenv("LLM_MODEL", "other")
	c, err = configuredModel()
	if err != nil || c.Key != "" || c.Name != "other" {
		t.Fatal("mixed credential sources", err)
	}
	t.Setenv("LLM_ENDPOINT", "http://example.org/v1/chat/completions")
	if _, err = configuredModel(); err == nil {
		t.Fatal("accepted plaintext remote")
	}
	t.Setenv("LLM_ENDPOINT", "")
	t.Setenv("LLM_MODEL", "")
	if err := os.WriteFile(file, []byte("providers: [fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = configuredModel(); err == nil || strings.Contains(err.Error(), "fixture") {
		t.Fatal("bad config error")
	}
}
