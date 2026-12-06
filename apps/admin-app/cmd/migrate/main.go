package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"github.com/ityuan/go-jeepay/pkg/database"
)

func main() {
	legacyPatchFrom := flag.String("legacy-patch-from", "", "原 Jeepay 数据库版本；仅在明确升级旧数据库时指定")
	flag.Parse()

	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		log.Fatal("必须配置 MYSQL_DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	db, err := database.OpenMySQL(ctx, dsn, database.MySQLPoolConfig{
		MaxOpenConns:    1,
		MaxIdleConns:    1,
		MultiStatements: true,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := database.RunAdminMigrations(ctx, db); err != nil {
		log.Fatal(err)
	}
	if *legacyPatchFrom != "" {
		if err := database.RunLegacyPatchMigrations(ctx, db, *legacyPatchFrom); err != nil {
			log.Fatal(err)
		}
	}
	log.Print("数据库迁移完成")
}
