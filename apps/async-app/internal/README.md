# async-app 内部模块

async-app 负责商户通知投递、主动查单、定时任务、消息消费、Inbox 去重和补偿编排。

消费者必须在同一个事务中完成业务副作用和 Inbox 去重标记，事务提交后才能 ACK 消息。通知重试必须有边界、可观测，并能安全处理重复投递。

建议模块：notify、scheduler、payment_query、refund_query、order_close、compensation、consumer、inbox、worker。
