# Outbox / Inbox 实现说明

## 生产者事务

1. 开启 MySQL 事务。
2. 锁定或条件更新本应用拥有的业务聚合。
3. 校验状态迁移和资金不变量。
4. 在同一事务中插入 t_event_outbox 记录。
5. 提交事务。
6. Dispatcher 使用 FOR UPDATE SKIP LOCKED 和租约领取记录。
7. 发布消息并等待 Broker Confirm；确认成功后才能标记已发布。

如果 Broker 已确认消息，但进程在标记已发布前崩溃，消息可能重复投递。这是预期行为。

## 消费者事务

使用 inbox.Process。它在唯一键 (consumer_name, event_id) 下插入 Inbox 去重记录，并在同一事务中执行消费者副作用。事务提交后才 ACK Broker。Handler 失败时事务回滚，消息保留为可重试状态。

## Broker 差异

RabbitMQ 使用持久化 Topic Exchange、每个订阅独立的持久化 Queue、持久化消息、Publisher Confirm 和手动 ACK。失败消息进入死信队列供人工或受控重放；自动延迟重试/退避策略仍需后续完善。

Redis Streams 使用每个逻辑订阅独立的 Consumer Group，成功处理后执行 XACK，并通过 XAUTOCLAIM 恢复长时间 Pending 的消息。必须谨慎配置 AOF、复制、内存限制和 Stream 保留策略。

## 运维要求

监控 Outbox 最老待处理时间、重试/死信数量、Publisher Confirm 失败、消费者延迟、Redis Pending Entry 和死信队列。消费者组仍需要历史 Entry 时禁止裁剪 Stream。切换 Broker 前必须停止消费者、排空并核对任务，再使用新驱动重启。
