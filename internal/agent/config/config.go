package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Mode string

const (
	ModeSolo Mode = "solo"
	ModeTeam Mode = "team"
)

const DefaultLocalEdgePort = 4319

// Protocol 是本机入口与上游共同使用的协议。第一阶段只支持同协议透传。
type Protocol string

const (
	ProtocolOpenAIResponses Protocol = "openai_responses"
	ProtocolOpenAIChat      Protocol = "openai_chat"
	ProtocolAnthropic       Protocol = "anthropic_messages"
)

func (p Protocol) Valid() bool {
	switch p {
	case ProtocolOpenAIResponses, ProtocolOpenAIChat, ProtocolAnthropic:
		return true
	}
	return false
}

// Provider 描述一个上游供应商。API Key 不进配置文件，只存系统钥匙串。
type Provider struct {
	ID       string   `json:"id"`
	Name     string   `json:"name,omitempty"`
	BaseURL  string   `json:"baseUrl"`
	Protocol Protocol `json:"protocol"`
	Models   []string `json:"models,omitempty"`
}

// Config 是 Agent 自身的配置，只描述本机行为，不保存任何供应商密钥。
type Config struct {
	Mode           Mode       `json:"mode"`
	LocalEdgePort  int        `json:"localEdgePort"`
	HubURL         string     `json:"hubUrl,omitempty"`
	Providers      []Provider `json:"providers,omitempty"`
	ActiveProvider string     `json:"activeProvider,omitempty"`
	// LocalEdgeToken 是本机回环入口的调用方令牌，不是供应商密钥。
	LocalEdgeToken string `json:"localEdgeToken,omitempty"`
	// RestoreOnExit 控制 agent 退出时是否恢复 Codex 配置，默认 true。
	RestoreOnExit *bool `json:"restoreOnExit,omitempty"`
}

func Default(mode Mode) Config {
	return Config{Mode: mode, LocalEdgePort: DefaultLocalEdgePort}
}

func (c Config) Validate() error {
	if c.LocalEdgePort < 1 || c.LocalEdgePort > 65535 {
		return fmt.Errorf("localEdgePort %d 超出范围", c.LocalEdgePort)
	}

	switch c.Mode {
	case ModeSolo:
		if c.HubURL != "" {
			return errors.New("solo 模式不应配置 hubUrl")
		}
	case ModeTeam:
		u, err := url.Parse(c.HubURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("team 模式需要有效的 hubUrl，当前为 %q", c.HubURL)
		}
	default:
		return fmt.Errorf("未知模式 %q，应为 solo 或 team", c.Mode)
	}

	seen := make(map[string]bool, len(c.Providers))
	for _, p := range c.Providers {
		if p.ID == "" {
			return errors.New("provider id 不能为空")
		}
		if seen[p.ID] {
			return fmt.Errorf("provider id %q 重复", p.ID)
		}
		seen[p.ID] = true
		if err := p.Validate(); err != nil {
			return fmt.Errorf("provider %q: %w", p.ID, err)
		}
	}

	if c.ActiveProvider != "" {
		if _, ok := c.Provider(c.ActiveProvider); !ok {
			return fmt.Errorf("activeProvider %q 不在 providers 中", c.ActiveProvider)
		}
	}
	return nil
}

func (p Provider) Validate() error {
	u, err := url.Parse(p.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("baseUrl 无效: %q", p.BaseURL)
	}
	if p.Protocol == "" {
		return errors.New("protocol 不能为空")
	}
	if !p.Protocol.Valid() {
		return fmt.Errorf("不支持的 protocol %q", p.Protocol)
	}
	return nil
}

// Provider 按 id 查找供应商。
func (c Config) Provider(id string) (Provider, bool) {
	for _, p := range c.Providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// UpsertProvider 新增或替换同 id 的供应商。
func (c *Config) UpsertProvider(p Provider) error {
	if err := p.Validate(); err != nil {
		return err
	}
	for i := range c.Providers {
		if c.Providers[i].ID == p.ID {
			c.Providers[i] = p
			return nil
		}
	}
	c.Providers = append(c.Providers, p)
	return nil
}

// RemoveProvider 删除供应商；如果它是当前供应商，一并清空。
func (c *Config) RemoveProvider(id string) bool {
	for i := range c.Providers {
		if c.Providers[i].ID == id {
			c.Providers = append(c.Providers[:i], c.Providers[i+1:]...)
			if c.ActiveProvider == id {
				c.ActiveProvider = ""
			}
			return true
		}
	}
	return false
}

// ModelSlugs 返回该供应商在 Codex 目录中的模型 id，格式为 provider/model。
func (p Provider) ModelSlugs() []string {
	out := make([]string, 0, len(p.Models))
	for _, m := range p.Models {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, p.ID+"/"+m)
		}
	}
	return out
}

// ModelSlugs 返回匹配协议的所有供应商模型，供 Codex 目录和路由使用。
func (c Config) ModelSlugs(protocol Protocol) []string {
	var out []string
	for _, p := range c.Providers {
		if p.Protocol == protocol {
			out = append(out, p.ModelSlugs()...)
		}
	}
	return out
}

// SplitModelSlug 把 provider/model 拆成供应商 id 和上游模型名。
func SplitModelSlug(slug string) (providerID, model string, ok bool) {
	at := strings.Index(slug, "/")
	if at <= 0 || at == len(slug)-1 {
		return "", "", false
	}
	return slug[:at], slug[at+1:], true
}

// RestoreCodexOnExit 返回退出时是否恢复 Codex 配置，默认 true。
func (c Config) RestoreCodexOnExit() bool {
	if c.RestoreOnExit == nil {
		return true
	}
	return *c.RestoreOnExit
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "aigate", "agent.json"), nil
}

// StatePath 返回与主配置同目录的运行时状态文件路径。
func StatePath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "codex-state.json")
}

// LogPath 返回本地入口日志路径。
func LogPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "logs", "edge.log")
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("解析 %s: %w", path, err)
	}
	return c, c.Validate()
}

// LoadOrNew 读取配置；文件不存在时返回默认 solo 配置。
func LoadOrNew(path string) (Config, error) {
	c, err := Load(path)
	if err == nil {
		return c, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}
	return Default(ModeSolo), nil
}

// Save 先写临时文件并 fsync，再 rename 替换，避免写一半的配置。
func Save(path string, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// NormalizeBaseURL 去掉末尾斜杠，便于拼接上游路径。
func NormalizeBaseURL(s string) string {
	return strings.TrimRight(strings.TrimSpace(s), "/")
}
