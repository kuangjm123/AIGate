// Package state 保存 Agent 的运行时状态，例如 Codex 是否已接线、退出时需要
// 恢复哪些字段。状态文件与主配置同目录，权限 0600。
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Codex 记录一次 Codex 接线的全部恢复信息。
type Codex struct {
	Connected  bool   `json:"connected"`
	ProviderID string `json:"providerId,omitempty"`
	Model      string `json:"model,omitempty"`

	CodexPath  string `json:"codexPath,omitempty"`
	BackupPath string `json:"backupPath,omitempty"`
	ConfigHash string `json:"configHash,omitempty"`

	CatalogPath  string `json:"catalogPath,omitempty"`
	CatalogHash  string `json:"catalogHash,omitempty"`
	CatalogOwned bool   `json:"catalogOwned,omitempty"`

	// Previous 保存接入前的顶层字段；nil 表示接入前不存在该字段。
	Previous map[string]*string `json:"previous,omitempty"`
	// Applied 保存我们写入的值，回滚时只有当前值仍等于它才恢复。
	Applied map[string]string `json:"applied,omitempty"`

	EdgePID         int  `json:"edgePid,omitempty"`
	EdgeStartedByUs bool `json:"edgeStartedByUs,omitempty"`
}

func Load(path string) (Codex, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Codex{}, nil
		}
		return Codex{}, err
	}
	var s Codex
	if err := json.Unmarshal(data, &s); err != nil {
		return Codex{}, fmt.Errorf("解析 %s: %w", path, err)
	}
	return s, nil
}

func Save(path string, s Codex) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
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

// Clear 删除状态文件（只用于显式清理）。
func Clear(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
