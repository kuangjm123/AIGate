// Package config 负责声明式配置：Provider、Model、Route、AgentProfile、Policy 的版本化发布（DESIGN.md §5.4）。
// 每次变更生成 revision，发布生成签名 snapshot。snapshot 不含明文供应商密钥，也不含本机路径或命令。
//
// 状态：占位。计划阶段：Phase 0。
package config
