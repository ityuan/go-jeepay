# Payment and refund state machine

This initial state contract is based on the pinned Jeepay backend source revision. Numeric values are wire/database compatibility values; do not renumber them.

## Payment order

| Value | State | Meaning |
|---:|---|---|
| 0 | INIT | Order persisted before channel interaction |
| 1 | ING | Channel processing, unknown or pending |
| 2 | SUCCESS | Payment confirmed successful |
| 3 | FAIL | Payment confirmed failed |
| 4 | CANCEL | Legacy enum value; no transition found in the audited core service path |
| 5 | REFUND | Legacy enum value; preserve it for compatibility |
| 6 | CLOSED | Order expired or closed |

Persisted transitions observed in PayOrderService:

- INIT -> ING
- INIT -> CLOSED
- ING -> SUCCESS
- ING -> FAIL
- ING -> CLOSED

For a synchronous channel result received while the order is INIT, the Java process service updates INIT -> ING and then ING -> SUCCESS/FAIL in the same database transaction. This is why the Go transition helper returns a two-step path for immediate success/failure.

Channel result mapping observed in AbstractPayOrderController:

- CONFIRM_SUCCESS: advance to SUCCESS.
- CONFIRM_FAIL: advance to FAIL.
- WAITING, UNKNOWN, API_RET_ERROR: advance to ING.
- SYS_ERROR: leave the persisted order in its current state (normally INIT).

The expiry task closes orders in INIT or ING. A timeout from a provider is not itself proof of failure; keep the order queryable and reconcile before retrying any provider operation.

## Refund order

| Value | State | Meaning |
|---:|---|---|
| 0 | INIT | Refund order created |
| 1 | ING | Refund request submitted/processing |
| 2 | SUCCESS | Refund confirmed |
| 3 | FAIL | Refund confirmed failed |
| 4 | CLOSED | Refund order expired/closed |

Observed transitions are INIT -> ING, ING -> SUCCESS, ING -> FAIL, and expiry closes INIT/ING. Successful refund processing updates the parent payment order's cumulative refunded amount and refund count transactionally.

The Go implementation adds an explicit reservation calculation so concurrent refunds cannot exceed the paid amount. The public state codes remain unchanged.

## Invariants

- Only the payment application writes payment/refund state.
- Duplicate callbacks and query results must be idempotent.
- A callback/query may advance state only through an allowed transition.
- Do not downgrade a terminal state.
- Unknown provider outcomes remain pending and are resolved by query/reconciliation.
- Parent payment refunded amount is the sum of confirmed refunds; in-flight reservations are tracked separately.
