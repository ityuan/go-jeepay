# payment-app 内部模块

payment-app 负责支付、退款、转账、分账、收银台、手续费/路由、幂等和交易状态。

支付/退款状态变更与对应 Outbox 事件必须在同一个本地 MySQL 事务中提交。上游结果未知时必须保持待查询/待对账状态，不能因为请求超时就直接转为失败。

建议模块：api、pay、refund、transfer、division、cashier、fee、routing、state、idempotency、outbox。
