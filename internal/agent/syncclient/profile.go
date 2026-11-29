// Package syncclient 负责拉取 Hub 下发的 AgentProfile、模型目录和策略，并上报应用结果
// （DESIGN.md §7.7）。当前只定义 wire 类型，轮询和上报在 Phase 0 实现。
package syncclient

// Profile 是 Hub 下发的声明式期望状态。不包含路径、文件内容或命令。
type Profile struct {
	ID                 string  `json:"profileId"`
	DeviceID           string  `json:"deviceId"`
	AgentID            string  `json:"agentId"`
	Mode               string  `json:"mode"`
	LocalEdgePortHint  int     `json:"localEdgePortHint"`
	CatalogRevision    string  `json:"catalogRevision"`
	PolicyRevision     string  `json:"policyRevision"`
	ClientKeyRef       *string `json:"clientKeyRef"`
	AllowedLocalModels bool    `json:"allowedLocalModels"`
	Revision           int64   `json:"revision"`
}
