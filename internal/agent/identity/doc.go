// Package identity 负责本机设备身份：Ed25519 密钥对生成、签名、轮换和吊销响应（DESIGN.md §5.3、§7.1）。
// 私钥通过 platform/keychain 存放。Team 模式使用；Solo 模式使用本机生成的身份和 loopback token。
//
// 状态：占位。计划阶段：Phase 0。
package identity
