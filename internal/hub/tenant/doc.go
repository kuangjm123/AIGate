// Package tenant 负责租户（工作区）、成员、角色和邀请（DESIGN.md §5.1、§5.2）。
// 角色写在 Membership 上，不写在 User 上。所有查询必须携带租户上下文。
//
// 状态：占位。计划阶段：Phase 0（最小模型）、Phase 1（邀请与角色）。
package tenant
