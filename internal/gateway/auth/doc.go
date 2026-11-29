// Package auth 负责数据面认证：解析 ClientKey 或设备短期令牌，得到租户、成员、设备和作用域（DESIGN.md §6.2）。
// 数据面不接受控制面会话；设备令牌不能管理租户。
//
// 状态：占位。计划阶段：Phase 0。
package auth
