// Package usage 定义一次模型请求的用量元数据（DESIGN.md §6.7）。
// 默认不含 prompt 或 reply 正文。
package usage

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type Source string

const (
	SourceHub   Source = "hub"
	SourceLocal Source = "local"
)

type Trust string

const (
	TrustVerified     Trust = "verified"
	TrustSelfReported Trust = "self_reported"
)

type Event struct {
	TenantID        string
	UserID          string
	DeviceID        string
	ClientKeyID     string
	Source          Source
	Trust           Trust
	ProviderID      string
	ModelAlias      string
	UpstreamModel   string
	RequestID       string
	IdempotencyKey  string
	InputTokens     int64
	OutputTokens    int64
	CacheTokens     int64
	ReasoningTokens int64
	CostMicroUSD    int64
	LatencyMs       int64
	Status          string
	ErrorCode       string
	StartedAt       time.Time
	FinishedAt      time.Time
}

var ErrInvalidEvent = errors.New("invalid usage event")

// Validate 检查租户归属、幂等键和 source/trust 组合。
// 中心请求必须是 verified；本机订阅只能是 self_reported，不能冒充中心计量。
func (e Event) Validate() error {
	if e.TenantID == "" {
		return fmt.Errorf("%w: tenant_id 为空", ErrInvalidEvent)
	}
	if e.IdempotencyKey == "" {
		return fmt.Errorf("%w: idempotency_key 为空", ErrInvalidEvent)
	}
	switch {
	case e.Source == SourceHub && e.Trust == TrustVerified:
	case e.Source == SourceLocal && e.Trust == TrustSelfReported:
	default:
		return fmt.Errorf("%w: source=%s 与 trust=%s 组合不允许", ErrInvalidEvent, e.Source, e.Trust)
	}
	return nil
}

type Recorder interface {
	Record(ctx context.Context, e Event) error
}
