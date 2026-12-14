package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agent-go/internal/model"
	"go.yaml.in/yaml/v3"
)

// 环境变量与配置文件整组选择，防止把文件里的密钥发往临时指定的地址。
func configuredModel() (model.Client, error) {
	var c model.Client
	c.Endpoint = strings.TrimSpace(os.Getenv("LLM_ENDPOINT"))
	c.Name = strings.TrimSpace(os.Getenv("LLM_MODEL"))
	c.Key = strings.TrimSpace(os.Getenv("LLM_API_KEY"))
	if c.Endpoint == "" && c.Name == "" && c.Key == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return c, err
		}
		path := filepath.Join(dir, "agent-go", "models.yaml")
		raw, err := os.ReadFile(path)
		if err != nil {
			return c, fmt.Errorf("请设置 LLM_ENDPOINT、LLM_MODEL 和所需的 LLM_API_KEY，或配置模型文件：%w", err)
		}
		var config struct {
			Default struct {
				Provider string
				Model    string
			} `yaml:"default_model"`
			Providers map[string]struct {
				Base string `yaml:"base_url"`
				Key  string `yaml:"api_key"`
			} `yaml:"providers"`
		}
		if yaml.Unmarshal(raw, &config) != nil {
			return c, errors.New("模型配置文件格式错误")
		}
		provider, ok := config.Providers[config.Default.Provider]
		if !ok || config.Default.Provider == "" || strings.TrimSpace(provider.Base) == "" {
			return c, errors.New("请检查 default_model.provider 和 base_url")
		}
		c.Endpoint = strings.TrimRight(strings.TrimSpace(provider.Base), "/") + "/chat/completions"
		c.Name = strings.TrimSpace(config.Default.Model)
		c.Key = strings.TrimSpace(provider.Key)
	}
	if c.Name == "" || c.Endpoint == "" {
		return c, errors.New("请同时配置 LLM_ENDPOINT 与 LLM_MODEL")
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return c, errors.New("模型接口地址无效")
	}
	local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return c, errors.New("远程模型接口必须使用 HTTPS")
	}
	c.HTTP = &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return c, nil
}
