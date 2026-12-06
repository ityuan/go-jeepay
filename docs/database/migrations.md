# 数据库迁移说明

本项目按 V1.0 方案使用 golang-migrate。SQL 文件内嵌在 Go 二进制中，运行服务时不需要手工导入 SQL，也不需要把 migrations 目录挂载进容器。

## 原版 SQL 来源

- 上游仓库：https://github.com/jeequan/jeepay
- 锁定 Commit：`e1ac9086d679826bab593f20431b7ecd292eb685`
- 初始化文件：`docs/sql/init.sql`，SHA `2f45a1f10ae8695406a3b3c3cc46b0abf129f552`
- 历史升级文件：`docs/sql/patch.sql`，SHA `0219344326940ba740f49768fadf88897e30f36c`

原始文件保存在 `migrations/legacy/source/`。初始化 SQL 同时作为 `000001_jeepay_init.up.sql` 执行；原 patch.sql 按文件内版本标题拆分为 16 个 golang-migrate 迁移片段，保留原语句及顺序。上游许可核查情况见 `migrations/legacy/source/NOTICE.md`。

## 首次安装

新建空数据库后直接启动 admin-app，或执行：

```bash
make migrate
```

迁移会按顺序执行：

1. `migrations/legacy/000001_jeepay_init.up.sql`：建立原版 Jeepay 表结构和初始化数据。
2. `migrations/admin/`：执行 Go-Jeepay admin-app 的增量结构变更。

原版 init.sql 包含开发用运营超管账号：用户名 `jeepay`，密码 `jeepay123`。首次登录后必须立即修改密码，不得在公网或生产环境保留该默认凭证。原始 SQL 不创建商户超管账号；商户账号应通过原系统商户初始化流程或受控管理流程创建。

## 已有 Jeepay 数据库接入

服务启动时会检查数据库：

- 如果数据库为空，执行原版初始化迁移。
- 如果检测到完整的原版 IAM 核心表，则将初始化迁移登记为已完成，不执行 init.sql，避免其 DROP TABLE 覆盖已有数据。
- 如果数据库非空但原版核心表不完整，服务会停止启动并报错，不会尝试重建数据库。

Go-Jeepay 自有元数据表 `gojeepay_migration_metadata` 会记录数据库来源：

- `fresh_init`：本项目通过原版 init.sql 全新初始化。
- `adopted`：接管已有 Jeepay 数据库。

接管旧数据库时不会自动执行 patch.sql。因为 patch.sql 是从多个历史版本演进的升级集合，其中包含 DROP TABLE、DELETE 和 ALTER 操作，必须先确认数据库准确版本并备份。

## 执行历史 patch.sql 升级

仅对确实处于对应旧版本的 adopted 数据库执行。先备份并确认当前版本，再指定源版本：

```bash
LEGACY_PATCH_FROM_VERSION=3.1.0 make migrate-legacy-patch
```

支持的源版本为：`1.1.0`、`1.1.1`、`1.4.0`、`1.5.1`、`1.6.0`、`1.7.0`、`1.8.0`、`1.9.0`、`1.10.0`、`1.11.0`、`1.12.0`、`1.13.0`、`1.14.0`、`1.15.0`、`2.1.0`、`3.0.0`、`3.1.0` 和 `NEXT`。迁移版本记录保存在 `schema_migrations_legacy_patch`，不会与初始化迁移或 admin-app 迁移混用。对 `fresh_init` 数据库执行历史 patch 会被程序拒绝。

注意：原版 v1.5.1 升级片段会重建 `t_transfer_order`，v1.6.0 升级片段会重建分账相关表。若源版本判断错误，可能丢失这些表中的数据。迁移脚本忠实保留原版行为，生产升级前必须在数据库副本上演练并核对每个版本片段。

## 迁移组与版本表

- `legacy/`：原版 Jeepay 初始化。
- `legacy/patches/`：原 patch.sql 的历史版本升级。
- `admin/`：admin-app 自有增量迁移。
- `payment/`、`channel/`、`async/`：其他应用的数据归属迁移。

不同迁移组使用独立的 `schema_migrations_*` 版本表。禁止手工删除迁移版本表或在未核对数据状态时使用 migrate force。
