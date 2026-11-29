// Package provider 定义上游模型供应商的统一接口。供应商响应、错误和重定向一律按不可信输入处理
// （DESIGN.md §10.1）。具体实现放在子包中，按协议划分。
package provider

import "github.com/kuangjm123/AIGate/pkg/protocol"

type Provider interface {
	ID() string
	Protocol() protocol.Protocol
}
