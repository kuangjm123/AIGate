// Package redis 封装可选的 Redis 客户端，用于多副本令牌桶和短期缓存（DESIGN.md §6.6）。
// 所有键都带 tenant_id。未配置时使用进程内实现。
//
// 状态：占位。计划阶段：Phase 1。
package redis
