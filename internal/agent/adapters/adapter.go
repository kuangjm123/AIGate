// Package adapters 定义编码 Agent 配置适配器的统一接口（DESIGN.md §7.3、§7.4）。
// 适配器是本机唯一写入 Agent 配置的地方；只改已知字段，保留未知字段。
package adapters

import (
	"context"

	"github.com/kuangjm123/AIGate/internal/agent/syncclient"
)

type Status string

const (
	StatusApplied     Status = "applied"
	StatusDrift       Status = "drift"
	StatusFailed      Status = "failed"
	StatusUnsupported Status = "unsupported"
)

type Adapter interface {
	ID() string
	Detect(ctx context.Context) (InstallState, error)
	Inspect(ctx context.Context) (CurrentConfig, error)
	Plan(ctx context.Context, p syncclient.Profile) (ChangeSet, error)
	Apply(ctx context.Context, cs ChangeSet) (AppliedState, error)
	Verify(ctx context.Context, applied AppliedState) (Status, error)
	Rollback(ctx context.Context, cs ChangeSet) (RestoredState, error)
}

type InstallState struct {
	Installed  bool
	Version    string
	ConfigPath string
}

type CurrentConfig struct {
	Path   string
	Hash   string
	Fields map[string]any
}

// ChangeSet 记录将写入的字段和写入前的值，回滚时只恢复仍等于 Set 的字段。
type ChangeSet struct {
	AgentID  string
	Path     string
	BaseHash string
	Set      map[string]any
	Previous map[string]any
}

type AppliedState struct {
	AgentID    string
	Path       string
	Hash       string
	BackupPath string
}

type RestoredState struct {
	AgentID string
	Path    string
}
