# Jeepay 兼容源码基线

V1.0 第一轮兼容性审计锁定以下公开源码版本：

| 组件 | 仓库 | 分支 | Commit |
|---|---|---|---|
| 后端 | https://github.com/jeequan/jeepay | master | e1ac9086d679826bab593f20431b7ecd292eb685 |
| UI | https://github.com/jeequan/jeepay-ui | main | 9c64a11719f2b5231256496dbbfa02d93fb8e16b |

以上版本仅作为审计基线，不代表已包含所有可选商业插件或部署定制。升级兼容目标时必须显式重新锁定版本，并重新运行 Golden Test Suite。

## 已从源码确认的行为

- 商户 API 请求继承 version、signType、sign、reqTime、mchNo、appId 字段。
- 当前通用签名类型为 MD5。签名时忽略 null 和空字符串字段；其余字段按 key=value& 拼接，按不区分大小写的顺序排序，最后追加 key=<appSecret>，MD5 摘要转为大写。
- API 响应外层字段为 code、msg、data、sign。成功码为 0 / SUCCESS；自定义业务失败码为 9999。
- 支付订单状态值为 0..6，退款订单状态值为 0..4，详见 api-inventory.md。
- 原版金额使用整数最小货币单位（人民币分）；原版币种示例为小写 cny。Go 领域内部将币种规范化为大写，但在需要时必须保留原始协议大小写。
