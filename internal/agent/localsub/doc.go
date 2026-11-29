// Package localsub 负责本机订阅桥接：只读发现本机已登录的订阅、在本机启动本机 CLI，并生成 local/* 模型（DESIGN.md §7.6）。
// 凭据不上传 Hub，不做账号池化。Team 默认关闭，由租户策略 allowedLocalModels 控制。
//
// 状态：占位。计划阶段：Phase 2（feature flag，首版仅 Claude Code）。
package localsub
