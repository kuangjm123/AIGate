// Package outbound 实现 Hub 出站策略：拒绝回环、私网、link-local 和 metadata 地址，
// 拨号时重新解析并校验 IP，不跟随跨源重定向（DESIGN.md §6.9、§10.4）。
// 代理、余额查询和价格目录下载同样走此策略。
//
// 状态：占位。计划阶段：Phase 0（供应商调用前必须就位）。
package outbound
