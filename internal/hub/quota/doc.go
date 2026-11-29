// Package quota 负责预算与限额：租户/成员/密钥/模型/设备维度的预算，以及 RPM/TPM 与并发（DESIGN.md §5.6、§6.6）。
// 硬限制在数据面执行；Redis 不可用时按租户策略决定 fail closed 或 fail open。
//
// 状态：占位。计划阶段：Phase 1。
package quota
