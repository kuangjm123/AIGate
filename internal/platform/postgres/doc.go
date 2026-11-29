// Package postgres 封装 PostgreSQL 连接池和启动时的 SQL 迁移（DESIGN.md §8.2）。
//
// 已实现：连接池、嵌入迁移的执行与记录。
// 未实现：每个事务的 SET LOCAL app.tenant_id 租户上下文（Phase 0）。
package postgres
