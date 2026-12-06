# Jeepay API 兼容清单（首批已核实）

源码依据：source-baseline.md 锁定的后端和 UI Commit。以下是首批已核实清单，不代表 Manager/Merchant API 全量盘点已经完成。

## 运营及商户平台认证

运营前端监听 9217，商户前端监听 9218；两套系统保留相同 URL，由端口/域名决定 MGR 或 MCH 认证上下文。

| 方法 | 路径 | 用途 | Java 来源 |
|---|---|---|---|
| GET | /api/anon/auth/vercode | 生成图片验证码 | Manager/Merchant AuthController |
| POST | /api/anon/auth/validate | 账号密码登录并返回 iToken | Manager/Merchant AuthController |
| GET | /api/current/user | 获取当前用户、权限 ID 和菜单树 | Manager CurrentUserController |

登录请求字段 ia、ip、vc、vt 均为 Base64 字符串；验证码 Redis 有效期 60 秒。成功响应 data 中包含 iToken。认证使用 BCrypt 密码校验、HS512 JWT 和 Redis 登录态，Token 有效期两小时并在有效请求时续期。

## 商户支付 API

| 方法 | 路径 | 用途 | Java 来源 |
|---|---|---|---|
| POST | /api/pay/unifiedOrder | 统一支付下单 | UnifiedOrderController |
| POST | /api/pay/query | 按 mchOrderNo 或 payOrderId 查询 | QueryOrderController |
| POST | /api/pay/close | 关闭支付订单 | CloseOrderController |
| POST | /api/refund/refundOrder | 创建退款 | RefundOrderController |
| POST | /api/refund/query | 按 mchRefundNo 或 refundOrderId 查询退款 | QueryRefundOrderController |
| POST | /api/transferOrder | 创建转账 | TransferOrderController |

商户开放 API 公共字段继承自 AbstractRQ / AbstractMchAppRQ：version、signType、sign、reqTime、mchNo 和 appId。

统一下单还包括 mchOrderNo、wayCode、amount、currency、clientIp、subject、body、notifyUrl、returnUrl、expiredTime、channelExtra、extParam 和 divisionMode。

退款还包括 mchOrderNo 或 payOrderId、mchRefundNo、refundAmount、currency、refundReason、clientIp、notifyUrl、channelExtra 和 extParam。

## 渠道回调及跳转

- /api/pay/notify/{ifCode}
- /api/pay/notify/{ifCode}/{payOrderId}
- /api/pay/return/{ifCode}
- /api/pay/return/{ifCode}/{payOrderId}

这些路由与具体渠道有关，必须保留各渠道的参数解析、验签、响应体/状态码和订单状态处理，不能统一替换成通用 ACK。

## 收银台 UI 路由

| 方法 | 路径 |
|---|---|
| POST | /api/cashier/redirectUrl |
| POST | /api/cashier/channelUserId |
| POST | /api/cashier/pay |
| POST | /api/cashier/payOrderInfo |
| POST | /api/cashier/cancelPay |

## Manager UI 其他认证相关请求

| 方法 | 路径 |
|---|---|
| GET | /api/auth/siteTitle |

该接口已在原 UI 请求代码中观察到，但本次尚未找到对应 Java Controller 实现，暂不实现推测行为。

## 响应结构及业务码

Java ApiRes 包含 code、msg、data、sign 字段；空字段的实际序列化行为仍需结合线上 JSON 配置及 Golden Fixture 验证。

- 0：SUCCESS
- 9999：自定义业务失败
- 10：系统错误
- 11：参数错误
- 12：数据库错误
- 5000：创建失败
- 5001：删除失败
- 5002：更新失败
- 5003：记录不存在
- 5004：权限错误

## 状态枚举

支付订单状态：
- 0 INIT — 订单已创建
- 1 ING — 支付处理中
- 2 SUCCESS
- 3 FAIL
- 4 CANCEL
- 5 REFUND
- 6 CLOSED

退款订单状态：
- 0 INIT
- 1 ING
- 2 SUCCESS
- 3 FAIL
- 4 CLOSED

支付订单其他字段：
- refundState：0 未退款，1 部分退款，2 全部退款
- divisionMode：0 禁止，1 自动，2 手动
- divisionState：0 无分账，1 等待，2 处理中，3 已完成

金额使用整数最小单位。不得推测或修改对外状态值。
