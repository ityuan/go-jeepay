# payment-app internal modules

Owns payment, refund, transfer, division, cashier, fee/routing, idempotency and transaction state.

Payment/refund state changes and their Outbox events must be committed in one local MySQL transaction. Unknown upstream outcomes remain pending for query/reconciliation; they are not converted to failure by a timeout.

Suggested packages: api, pay, refund, transfer, division, cashier, fee, routing, state, idempotency and outbox.
