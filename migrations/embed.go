// Package migrations 把 SQL 迁移文件嵌入二进制，供 hub 启动时执行。
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
