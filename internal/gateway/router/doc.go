// Package router 负责模型别名到路由目标的解析：优先级、权重、回退和健康检查（DESIGN.md §6.3）。
// 供应商失败时仅在未向客户端发送首字节前重试。不执行用户脚本，不接受任意 URL。
//
// 状态：占位。计划阶段：Phase 0（单目标）、Phase 1（回退与权重）。
package router
