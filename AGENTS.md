# Go-Jeepay engineering rules

This repository implements the Go-Jeepay V1.0 architecture.

## Architecture
- Keep exactly four deployable applications: admin-app, payment-app, channel-app and async-app.
- Keep business modules isolated by domain inside each app; do not create a new deployment unit without an ADR.
- Use go-zero for HTTP services and versioned Protobuf files for internal contracts.
- Each business datum has one authoritative writing application. Never write another application's tables directly.
- Keep shared packages infrastructure-focused; do not put application business rules in pkg.

## Compatibility
- Treat the selected Jeepay Java source revision and original UI as the compatibility baseline.
- Do not invent API paths, response codes, field types, status values or signing rules.
- Do not change the original UI to accommodate the Go implementation.
- Record compatibility behavior as golden fixtures and tests before declaring an endpoint compatible.

## Payment safety
- Never use float32 or float64 for money.
- Use explicit payment/refund state transitions and database concurrency control.
- Treat upstream timeouts as unknown outcomes, not as failures.
- Never retry a payment/refund submission blindly; query the upstream result first.
- Every externally retried operation must have a stable idempotency key.
- Keep business updates and Outbox insertion in the same MySQL transaction.
- Keep Inbox deduplication and consumer side effects in the same transaction.
- Design for at-least-once delivery plus idempotent effects, not exactly-once delivery.
- Do not route production traffic until channel verification, reconciliation, recovery and rollback tests pass.

## Messaging and security
- Business code depends on pkg/mq interfaces, never directly on RabbitMQ or Redis clients.
- RabbitMQ is the default driver; Redis Streams is an alternative selected at startup.
- A subscription name represents an independent logical consumer group.
- Preserve failed messages for retry or dead-letter handling; monitor pending and dead-letter counts.
- Never log merchant secrets, private keys, authorization headers or sensitive callback payloads.
- Store credentials encrypted and support key rotation.
- All SQL values must be parameterized.
- Every schema change must have an ordered migration and rollback where safe.
- Run gofmt, go test ./... and go vet ./... before proposing a change.
- Record material architecture changes in docs/architecture/decisions.
