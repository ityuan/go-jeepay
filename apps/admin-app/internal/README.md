# admin-app 内部模块

admin-app 是后台管理及基础业务应用，负责 Manager API、Merchant API、IAM、商户、服务商、支付配置和报表查询。

## 当前实现

- `internal/iam/auth`：运营及商户登录、验证码、JWT/iToken、会话续期、菜单权限。
- `internal/iam/repository`：基于原 Jeepay 表结构的 MySQL 查询。
- `internal/api`：兼容原前端的 HTTP 路由和响应结构。
- `internal/server`：go-zero HTTP 服务、双端口和依赖健康检查。

运营平台监听 9217，商户平台监听 9218。两个系统复用相同 API 路径，但使用独立 Redis DB 和 JWT 密钥。

## 数据所有权

admin-app 是用户、角色、菜单、商户、服务商和支付配置数据的权威写入方。payment-app 与 channel-app 不得直接修改这些表。

所有新增注释和 Markdown 文档使用中文。新增接口必须以锁定版本的 Java Controller、Service、Mapper 和原版 Vue 请求代码为依据。
