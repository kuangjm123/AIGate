package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

type Mode string

const (
	ModeSolo Mode = "solo"
	ModeTeam Mode = "team"
)

const DefaultLocalEdgePort = 4319

// Config 是 Agent 自身的配置，只描述本机行为，不保存任何供应商密钥。
type Config struct {
	Mode          Mode   `json:"mode"`
	LocalEdgePort int    `json:"localEdgePort"`
	HubURL        string `json:"hubUrl,omitempty"`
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
	return nil
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "AIGate", "agent.json"), nil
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
