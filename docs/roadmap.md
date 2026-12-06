# V1.0 implementation roadmap

## Increment 0 — repository bootstrap (current)
- [x] Four application entrypoints and health endpoints.
- [x] Monorepo and engineering rules.
- [x] Integer minor-unit money primitive and tests.
- [x] MySQL connection helper.
- [x] RabbitMQ and Redis Streams broker implementations.
- [x] Outbox store/dispatcher and Inbox transaction helper.
- [x] Initial Outbox/Inbox/callback migrations.
- [x] Docker Compose and CI workflow.
- [ ] Run CI and resolve any compile/runtime issues.
- [ ] Add dependency health/readiness checks.

## Increment 1 — source audit and compatibility foundation
- [ ] Pin backend and UI commits.
- [ ] Inventory routes, response shapes, error codes, database schema and provider adapters.
- [ ] Build golden request/response fixtures from the Java implementation.
- [ ] Implement Jeepay response/auth/signature compatibility based on source evidence.

## Increment 2 — admin-app
- [ ] Login, token lifecycle, IAM and data-scope enforcement.
- [ ] Merchant, app, service provider and channel configuration.
- [ ] Report read models and audit logs.

## Increment 3 — payment-app
- [ ] Payment aggregate and explicit state machine.
- [ ] Idempotent unified order and query.
- [ ] Refund reservations and concurrent refund protection.
- [ ] Transfer/division/cashier and fee calculation.
- [ ] Transactional Outbox integration and reconciliation.

## Increment 4 — channel-app
- [ ] Adapter registry and capability model.
- [ ] Mock adapter and callback persistence.
- [ ] Provider adapters migrated one by one from audited source.
- [ ] Signature, certificate rotation, timeout and unknown-outcome handling.

## Increment 5 — async-app
- [ ] Merchant notification delivery and retry.
- [ ] Payment/refund polling, close and compensation jobs.
- [ ] Inbox consumers, dead-letter replay and operational metrics.

## Increment 6 — migration and release
- [ ] Java-Go data migration and ownership routing.
- [ ] Shadow/golden tests and merchant-by-merchant canary.
- [ ] Payment/refund reconciliation and rollback rehearsal.
- [ ] Security and load tests before production traffic.
