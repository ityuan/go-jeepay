package migrations

import "embed"

// Files 内嵌全部 SQL 迁移文件，服务启动时无需挂载外部 SQL 目录。
//
//go:embed legacy/*.sql legacy/source/*.sql legacy/patches/*.sql admin/*.sql payment/*.sql channel/*.sql async/*.sql
var Files embed.FS
