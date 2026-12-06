# 数据库迁移目录

数据库迁移统一使用 golang-migrate，并通过 Go embed 内嵌到应用中。

- `legacy/`：原版 Jeepay 初始化快照和历史 SQL 来源。
- `legacy/patches/`：原版 patch.sql 按版本标题拆分的升级片段。
- `admin/`：admin-app 用户、角色、菜单及认证相关增量结构。
- `payment/`：payment-app 所有的交易数据结构。
- `channel/`：channel-app 所有的渠道回调及审计数据结构。
- `async/`：async-app 所有的 Inbox、任务和通知数据结构。

admin-app 启动时只执行原版初始化基线（空库）或接管现有原版表结构，并执行 admin 组迁移。历史 patch.sql 不会自动执行，必须根据实际原 Jeepay 源版本显式指定，避免误删历史数据。

原版 init.sql 包含 `DROP TABLE IF EXISTS` 和开发默认账号 `jeepay / jeepay123`。初始化只允许在空数据库执行，默认账号首次登录后必须立即修改密码。
