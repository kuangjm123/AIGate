// Package usage 负责用量账本：中心请求的 UsageEvent 落库、本机元数据接入、每日聚合与导出（DESIGN.md §5.6、§6.7）。
// 写入通过幂等键去重；请求成功不依赖用量写入完成。
//
// 状态：占位。计划阶段：Phase 0（最小记录）、Phase 1（页面与聚合）。
package usage
