# channel-app 内部模块

channel-app 负责支付渠道适配器、渠道凭证访问、渠道专属请求/响应映射、回调认证和回调持久化。

渠道适配器只向 payment-app 上报处理结果，不得直接修改支付/退款聚合数据。按照渠道协议要求，先持久化回调，再向渠道 ACK，随后发布带版本号的领域事件。

建议模块：adapter、registry、capability、callback、credential、rpc。
