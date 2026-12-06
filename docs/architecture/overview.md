# Go-Jeepay V1.0 architecture baseline

## Deployment boundary

The system has four independently deployable applications:

- admin-app: manager/merchant API, IAM, merchant and channel configuration, reports.
- payment-app: payment/refund/transfer/division/cashier and authoritative transaction state.
- channel-app: provider adapters, credential access, callback verification and callback persistence.
- async-app: merchant notifications, polling, scheduling, consumers and compensation.

Modules remain domain-oriented inside each app. Do not split them into more deployments during the bootstrap phase.

## Communication and ownership

- External HTTP compatibility is implemented at the edge and must be verified against the pinned Jeepay Java revision.
- Internal synchronous calls use versioned gRPC contracts.
- Cross-application asynchronous events use the shared MQ contract.
- Each application owns its write model. A service must not update another application's tables.
- A shared MySQL cluster is acceptable initially, but credentials and repository boundaries must enforce ownership.

## Data and money

- MySQL is authoritative for payment and refund state.
- Redis is a cache/coordination aid, never the source of truth for balances or refundable amounts.
- Store amounts as integer minor units and currency. Currency exponent and rounding are explicit protocol-boundary rules.
- Use database transactions and row locking or conditional updates for concurrent financial operations.

## Messaging

RabbitMQ is the default driver. Redis Streams is selectable at startup via MQ_DRIVER. Business code uses pkg/mq only.

Outbox insertion must share the transaction that changes the aggregate. Inbox deduplication and consumer side effects must share one transaction. Delivery is at least once; consumers must be idempotent.

## Current implementation status

The bootstrap currently supplies process health routes, four app entrypoints, shared money arithmetic, MySQL connection helper, RabbitMQ/Redis Streams broker drivers, Outbox store/dispatcher, Inbox transaction helper and initial migrations.

The app HTTP handlers are not Jeepay-compatible business APIs yet. Payment and channel logic, authentication, Protobuf generation, compatibility fixtures, reconciliation and production operations remain to be implemented and tested.
