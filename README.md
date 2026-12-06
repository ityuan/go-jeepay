# Go-Jeepay

Jeepay 聚合支付平台的 Go 语言重构实现。

> **架构基线：V1.0。** 本仓库从空仓库开始逐步实现四应用 Monorepo、共享基础设施和兼容迁移能力。当前仍处于开发阶段，只有已完成源码核对和测试的接口才可用于联调；在支付状态、渠道、对账、安全和故障恢复工作全部完成前，**不得承接真实资金交易流量**。

## 应用架构

系统包含四个可独立部署的应用：

| 应用 | 职责 | 默认 HTTP 端口 |
|---|---|---:|
| `admin-app` | 运营/商户后台 API、IAM、商户和支付配置 | 9217（运营）、9218（商户） |
| `payment-app` | 支付、退款、转账、分账、收银台及交易状态 | 9216 |
| `channel-app` | 支付渠道适配器、凭证管理、回调验签和持久化 | 9219 |
| `async-app` | 商户通知、主动查单、定时任务和补偿 | 9220 |

技术基线：

- Go 和 go-zero
- MySQL 8、Redis
- 内部服务调用使用 gRPC/Protobuf
- RabbitMQ 为默认消息驱动，Redis Streams 为可选驱动
- 使用事务 Outbox、消费者 Inbox 和幂等处理
- 本地使用 Docker Compose；后续部署目标为 Kubernetes

原版 Jeepay UI 和外部 API 契约是兼容目标。后端已按锁定版本迁移运营/商户登录、用户、角色、用户角色关联、角色权限关联、菜单和当前用户接口；GitHub Actions 使用原版 SQL 初始化 MySQL 8.4、Redis 7.4，并对管理 API 执行 HTTP 集成测试。浏览器启动原版 Vue 项目进行完整人工验收仍是后续工作。

## 仓库目录

```text
apps/       四个可部署应用
pkg/        共享基础设施和领域原语
proto/      带版本号的 gRPC 契约
migrations/ 按数据归属应用组织的数据库迁移
configs/    本地配置示例
deploy/     Compose、网关和容器构建文件
docs/       架构、决策和实施计划
tests/      兼容性、集成和端到端测试
```

## 本地开发

环境要求：Go 1.23+、Docker、Docker Compose。

```bash
make test
make build
docker compose -f deploy/compose/docker-compose.yml up --build
```

Compose 会创建空 MySQL 数据库。admin-app 启动时使用内嵌的 golang-migrate 自动执行原版 Jeepay `docs/sql/init.sql` 和 admin-app 增量迁移，不需要手工导入 SQL。原版初始化脚本会创建开发超管账号 `jeepay / jeepay123`，首次登录后必须立即修改密码。已有 Jeepay 数据库会被识别并登记初始化基线，不会重放含 DROP TABLE 的初始化 SQL；历史 `patch.sql` 必须根据实际源版本显式执行，详见 [数据库迁移说明](docs/database/migrations.md)。

## admin-app 当前业务范围

- 运营平台：用户、角色、用户角色、角色菜单授权、菜单树和个人资料管理。
- 商户平台：按商户归属隔离的用户、角色和菜单授权管理。
- 密码修改、用户停用、用户删除及权限变化会撤销受影响的 Redis iToken 会话。
- 新用户默认密码沿用原版 Java 规则 `jeepay666`；全新数据库默认运营超管为 `jeepay / jeepay123`，首次登录必须修改。

接口清单和迁移细节见 [admin-app 认证与 IAM 迁移记录](docs/admin/登录认证迁移.md)。

## 重要安全边界

在以下工作完成前，不得将生产支付流量切换到本仓库：

1. 对照锁定版本 Jeepay 源码完成 API 和数据库兼容清单。
2. 完成支付/退款状态机、幂等和数据库并发集成测试。
3. 完成渠道回调认证和交易对账测试。
4. 完成 Outbox/Inbox 事务一致性和崩溃恢复测试。
5. 完成安全评审、运维监控、备份和回滚演练。

详见 [架构总览](docs/architecture/overview.md) 和 [实施路线图](docs/roadmap.md)。
