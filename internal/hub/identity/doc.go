// Package identity 负责 Hub 用户身份：密码注册/登录、OIDC、邮箱 magic link 兜底和控制台会话
// （DESIGN.md §5.2）。设备认证独立于本包。
//
// 当前实现：密码注册与登录、Argon2id 哈希、HS256 JWT、开发环境自动验证邮箱。
// 未实现：OIDC、magic link、邮箱验证邮件、密码找回、登录限流与锁定。
package identity
