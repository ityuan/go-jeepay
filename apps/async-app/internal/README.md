# async-app internal modules

Owns merchant notification delivery, polling, scheduled work, message consumers, Inbox deduplication and compensation orchestration.

Consumers must apply their business side effect and Inbox marker in one transaction, then acknowledge the broker. Notification retries must be bounded, observable and safe against duplicate delivery.

Suggested packages: notify, scheduler, payment_query, refund_query, order_close, compensation, consumer, inbox and worker.
