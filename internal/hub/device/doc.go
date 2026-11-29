// Package device 负责设备注册表：配对、设备公钥、心跳、版本、吊销（DESIGN.md §5.3）。
// 一台设备只属于一个租户。吊销后数据面必须立即拒绝该设备令牌。
//
// 状态：占位。计划阶段：Phase 0（配对）、Phase 1（吊销与设备列表）。
package device
