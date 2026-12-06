# 配置说明

本地环境变量模板为 `local.env.example`。复制为本地 `.env` 后，必须替换所有开发环境凭证和 JWT 密钥。

admin-app 使用以下配置连接原 Jeepay 数据库和 Redis：

- `MYSQL_DSN`：MySQL DSN，必须启用 `parseTime=true`。
- `REDIS_ADDR`、`REDIS_PASSWORD`：Redis 连接信息。
- `REDIS_DB_MANAGER=1`、`REDIS_DB_MERCHANT=2`：与原版运营平台/商户平台 Redis 库编号一致。
- `JWT_SECRET_MANAGER`、`JWT_SECRET_MERCHANT`：两个系统分别使用不同的强随机密钥。
- `HTTP_PORT_MANAGER=9217`、`HTTP_PORT_MERCHANT=9218`：两个后台入口端口。

首次启动 admin-app 会自动执行内嵌数据库迁移；也可以在连接到目标数据库后执行 `make migrate`。全新数据库会导入原版开发超管账号 `jeepay / jeepay123`，首次登录必须修改密码。旧库接管和 patch 升级规则见 `docs/database/migrations.md`。

payment-app、channel-app 和 async-app 当前仍处于基础设施接线阶段；除 HTTP 端口外，其业务数据库和消息驱动配置尚未全部接入。

生产环境密钥必须通过密钥管理服务注入，禁止提交到 Git 仓库。
