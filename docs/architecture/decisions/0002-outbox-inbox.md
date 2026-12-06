# ADR-0002: Transactional Outbox and Inbox

- Status: Accepted
- Date: 2026-12-06

## Context

A payment state change and a broker publish cannot be made atomic with a normal MySQL transaction. Consumers can also receive duplicate deliveries after publisher or consumer crashes.

## Decision

Persist the Outbox row in the same local transaction as the business aggregate update. Dispatch rows with a database lease and broker confirmation. Consumers insert an Inbox deduplication row and apply business effects in the same transaction, then acknowledge the broker message.

## Consequences

- Delivery is at least once, not exactly once.
- Duplicate event delivery is expected and must be harmless.
- Expired processing leases must be reclaimable after worker crashes.
- Outbox lease recovery and Inbox retention/archival require operational policies.
- RabbitMQ and Redis Streams drivers must preserve the same application-level delivery contract.
