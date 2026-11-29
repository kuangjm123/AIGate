// Package edge 实现本机 Local Edge：只监听 127.0.0.1 的统一入口，合并 central/* 与 local/* 模型目录，
// 校验 LocalEdgeToken 后换取设备短期令牌转发 Hub（DESIGN.md §7.5）。
// LocalEdgeToken 绝不发送给 Hub。
//
// 状态：占位。计划阶段：Phase 0。
package edge
