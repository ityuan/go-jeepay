# Outbox / Inbox implementation notes

## Producer transaction

1. Begin a MySQL transaction.
2. Lock or conditionally update the owned aggregate.
3. Validate the state transition and financial invariants.
4. Insert a row into t_event_outbox using the same transaction.
5. Commit.
6. A dispatcher claims rows using FOR UPDATE SKIP LOCKED and a lease.
7. Publish with broker confirmation; mark published only after confirmation.

A crash after broker confirmation but before marking published can produce a duplicate. This is expected.

## Consumer transaction

Use inbox.Process. It inserts (consumer_name, event_id) under a unique key and runs the consumer side effect in the same transaction. ACK the broker only after the transaction commits. If the handler fails, the transaction rolls back and the broker delivery remains retryable.

## Broker differences

RabbitMQ uses durable topic exchanges, durable per-subscription queues, persistent messages, publisher confirms and manual acknowledgements. Failed deliveries are dead-lettered for controlled replay; automated delayed retry/backoff policy is still an operational follow-up.

Redis Streams uses a consumer group per logical subscription, XACK after successful processing and XAUTOCLAIM to recover idle pending messages. Configure AOF, replication, memory limits and stream retention deliberately.

## Operational requirements

Monitor pending Outbox age, retry/dead counts, publisher confirm failures, consumer lag, Redis pending entries and dead-letter queues. Do not trim streams while consumer groups still need entries. Broker switching requires stopping consumers, draining/reconciling work and restarting with the new driver.
