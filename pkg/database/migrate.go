package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	mysqlmigrate "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	projectmigrations "github.com/ityuan/go-jeepay/migrations"
)

const (
	legacyMigrationTable      = "schema_migrations_legacy"
	adminMigrationTable       = "schema_migrations_admin"
	legacyPatchMigrationTable = "schema_migrations_legacy_patch"
)

// RunAdminMigrations 初始化或接管原 Jeepay 管理数据表，并执行 admin-app 的增量迁移。
//
// 原版 init.sql 含 DROP TABLE，只有空数据库才允许执行。检测到完整原版表结构时，
// 本函数只登记初始化基线，不重放初始化 SQL，避免覆盖已有用户、商户和交易数据。
func RunAdminMigrations(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("数据库连接不能为空")
	}

	state, err := inspectLegacySchema(ctx, db)
	if err != nil {
		return err
	}

	legacy, err := newMigrator(ctx, db, "legacy", legacyMigrationTable)
	if err != nil {
		return fmt.Errorf("创建 Jeepay 初始化迁移器：%w", err)
	}
	defer closeMigrator(legacy)

	switch state {
	case legacySchemaEmpty:
		if err := migrateUp(legacy); err != nil {
			return fmt.Errorf("执行原 Jeepay 初始化 SQL：%w", err)
		}
	case legacySchemaPresent:
		if err := adoptLegacyBaseline(legacy); err != nil {
			return fmt.Errorf("登记原 Jeepay 数据库基线：%w", err)
		}
	default:
		return errors.New("无法识别数据库状态")
	}

	admin, err := newMigrator(ctx, db, "admin", adminMigrationTable)
	if err != nil {
		return fmt.Errorf("创建 admin-app 迁移器：%w", err)
	}
	defer closeMigrator(admin)
	if err := migrateUp(admin); err != nil {
		return fmt.Errorf("执行 admin-app 数据库迁移：%w", err)
	}
	mode := "adopted"
	if state == legacySchemaEmpty {
		mode = "fresh_init"
	}
	if err := recordLegacySchemaMode(ctx, db, mode); err != nil {
		return err
	}
	return nil
}

// RunLegacyPatchMigrations 按明确指定的原 Jeepay 版本执行历史 patch.sql 增量。
//
// 该操作不会在服务启动时自动执行，因为 patch.sql 是面向不同历史版本的升级集合，
// 部分片段会重建历史表。执行前必须确认数据库版本并完成备份。
func RunLegacyPatchMigrations(ctx context.Context, db *sql.DB, fromVersion string) error {
	if db == nil {
		return errors.New("数据库连接不能为空")
	}
	baseline, ok := legacyPatchBaselines[strings.TrimSpace(fromVersion)]
	if !ok {
		return fmt.Errorf("不支持的 Jeepay 源版本 %q；请使用迁移文档列出的明确版本", fromVersion)
	}

	state, err := inspectLegacySchema(ctx, db)
	if err != nil {
		return err
	}
	if state != legacySchemaPresent {
		return errors.New("历史 patch 迁移要求数据库已经存在完整的原 Jeepay 表结构")
	}
	var schemaMode string
	if err := db.QueryRowContext(ctx,
		"SELECT meta_value FROM gojeepay_migration_metadata WHERE meta_key = 'legacy_schema_mode'",
	).Scan(&schemaMode); err != nil {
		return fmt.Errorf("读取原版数据库接管标记：%w", err)
	}
	if schemaMode != "adopted" {
		return errors.New("当前数据库由原版 init.sql 全新初始化，无需执行历史 patch.sql；拒绝应用可能重建历史表的升级片段")
	}

	patches, err := newMigrator(ctx, db, "legacy/patches", legacyPatchMigrationTable)
	if err != nil {
		return fmt.Errorf("创建 Jeepay 历史升级迁移器：%w", err)
	}
	defer closeMigrator(patches)

	version, dirty, err := patches.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		if err := patches.Force(int(baseline)); err != nil {
			return fmt.Errorf("登记 Jeepay %s 历史版本：%w", fromVersion, err)
		}
	} else if err != nil {
		return fmt.Errorf("读取 Jeepay 历史升级版本：%w", err)
	} else {
		if dirty {
			return fmt.Errorf("Jeepay 历史升级迁移处于 dirty 状态，当前版本 %d；请先人工核查数据库", version)
		}
		if version < baseline {
			return fmt.Errorf("历史升级记录版本 %d 早于指定源版本 %s（基线 %d），拒绝覆盖迁移记录", version, fromVersion, baseline)
		}
	}
	if err := migrateUp(patches); err != nil {
		return fmt.Errorf("执行 Jeepay 历史 patch 升级：%w", err)
	}
	return nil
}


func recordLegacySchemaMode(ctx context.Context, db *sql.DB, mode string) error {
	if mode != "fresh_init" && mode != "adopted" {
		return fmt.Errorf("无效的原版数据库模式：%s", mode)
	}
	_, err := db.ExecContext(ctx,
		"INSERT IGNORE INTO gojeepay_migration_metadata (meta_key, meta_value) VALUES ('legacy_schema_mode', ?)",
		mode,
	)
	if err != nil {
		return fmt.Errorf("记录原版数据库初始化模式：%w", err)
	}
	return nil
}

type legacySchemaState int

const (
	legacySchemaEmpty legacySchemaState = iota
	legacySchemaPresent
)

var requiredLegacyTables = []string{
	"t_sys_user",
	"t_sys_user_auth",
	"t_sys_user_role_rela",
	"t_sys_role",
	"t_sys_role_ent_rela",
	"t_sys_entitlement",
}

func inspectLegacySchema(ctx context.Context, db *sql.DB) (legacySchemaState, error) {
	var tableCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema = DATABASE()
		  AND table_type = 'BASE TABLE'
		  AND table_name NOT LIKE 'schema_migrations_%'
	`).Scan(&tableCount); err != nil {
		return legacySchemaEmpty, fmt.Errorf("检查数据库表：%w", err)
	}
	if tableCount == 0 {
		return legacySchemaEmpty, nil
	}

	var legacyCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema = DATABASE()
		  AND table_type = 'BASE TABLE'
		  AND table_name IN (?, ?, ?, ?, ?, ?)
	`,
		requiredLegacyTables[0], requiredLegacyTables[1], requiredLegacyTables[2],
		requiredLegacyTables[3], requiredLegacyTables[4], requiredLegacyTables[5],
	).Scan(&legacyCount); err != nil {
		return legacySchemaEmpty, fmt.Errorf("检查原 Jeepay 表结构：%w", err)
	}
	if legacyCount != len(requiredLegacyTables) {
		return legacySchemaEmpty, fmt.Errorf(
			"数据库已有 %d 张业务表，但未检测到完整 Jeepay IAM 表结构；为避免 init.sql 的 DROP TABLE 删除现有数据，已停止自动初始化",
			tableCount,
		)
	}
	return legacySchemaPresent, nil
}

func newMigrator(ctx context.Context, db *sql.DB, sourcePath, tableName string) (*migrate.Migrate, error) {
	source, err := iofs.New(projectmigrations.Files, sourcePath)
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	driver, err := mysqlmigrate.WithConnection(ctx, conn, &mysqlmigrate.Config{
		MigrationsTable: tableName,
	})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return migrate.NewWithInstance("iofs", source, "mysql", driver)
}

func closeMigrator(m *migrate.Migrate) {
	if m == nil {
		return
	}
	_, _ = m.Close()
}

func adoptLegacyBaseline(m *migrate.Migrate) error {
	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return m.Force(1)
	}
	if err != nil {
		return err
	}
	if dirty {
		return fmt.Errorf("初始化迁移处于 dirty 状态，当前版本 %d", version)
	}
	if version == 0 {
		return m.Force(1)
	}
	return nil
}

func migrateUp(m *migrate.Migrate) error {
	err := m.Up()
	if errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	return err
}

var legacyPatchBaselines = map[string]uint{
	"1.1.0":  0,
	"1.1.1":  1,
	"1.4.0":  2,
	"1.5.1":  2,
	"1.6.0":  3,
	"1.7.0":  4,
	"1.8.0":  5,
	"1.9.0":  6,
	"1.10.0": 7,
	"1.11.0": 8,
	"1.12.0": 9,
	"1.13.0": 10,
	"1.14.0": 11,
	"1.15.0": 12,
	"2.1.0":  13,
	"3.0.0":  14,
	"3.1.0":  15,
	"NEXT":   16,
}
