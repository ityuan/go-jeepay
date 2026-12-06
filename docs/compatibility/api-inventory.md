# Verified Jeepay API inventory — initial slice

Source: pinned backend/UI revisions in source-baseline.md. This is a verified initial slice, not yet the complete manager/merchant API inventory.

## Merchant payment API

| Method | Path | Purpose | Source |
|---|---|---|---|
| POST | /api/pay/unifiedOrder | Unified payment order | UnifiedOrderController |
| POST | /api/pay/query | Query by mchOrderNo or payOrderId | QueryOrderController |
| POST | /api/pay/close | Close a payment order | CloseOrderController |
| POST | /api/refund/refundOrder | Create refund | RefundOrderController |
| POST | /api/refund/query | Query refund by mchRefundNo or refundOrderId | QueryRefundOrderController |
| POST | /api/transferOrder | Create transfer | TransferOrderController |

Common merchant request fields inherited from AbstractRQ / AbstractMchAppRQ: version, signType, sign, reqTime, mchNo and appId.

Unified order additionally includes mchOrderNo, wayCode, amount, currency, clientIp, subject, body, notifyUrl, returnUrl, expiredTime, channelExtra, extParam and divisionMode.

Refund additionally includes mchOrderNo or payOrderId, mchRefundNo, refundAmount, currency, refundReason, clientIp, notifyUrl, channelExtra and extParam.

## Provider callback and return

- /api/pay/notify/{ifCode}
- /api/pay/notify/{ifCode}/{payOrderId}
- /api/pay/return/{ifCode}
- /api/pay/return/{ifCode}/{payOrderId}

These routes are provider-specific. Preserve provider parsing, verification, response body/status and order-state behavior; do not replace them with a generic callback ACK.

## Cashier UI routes observed in the original cashier client

| Method | Path |
|---|---|
| POST | /api/cashier/redirectUrl |
| POST | /api/cashier/channelUserId |
| POST | /api/cashier/pay |
| POST | /api/cashier/payOrderInfo |
| POST | /api/cashier/cancelPay |

## Manager UI authentication routes observed in the original manager client

| Method | Path |
|---|---|
| POST | /api/anon/auth/validate |
| GET | /api/anon/auth/vercode |
| GET | /api/current/user |
| GET | /api/auth/siteTitle |

## Response envelope and codes

The Java ApiRes envelope contains code, msg, data and sign (including null fields unless the serializer configuration says otherwise).

- 0: SUCCESS
- 9999: custom business failure
- 10: system error
- 11: parameter error
- 12: database error
- 5000: create failed
- 5001: delete failed
- 5002: update failed
- 5003: record not found
- 5004: permission error

## State enums verified in source

Payment order state:
- 0 INIT — order created
- 1 ING — payment in progress
- 2 SUCCESS
- 3 FAIL
- 4 CANCEL
- 5 REFUND
- 6 CLOSED

Refund order state:
- 0 INIT
- 1 ING
- 2 SUCCESS
- 3 FAIL
- 4 CLOSED

Additional payment-order fields:
- refundState: 0 none, 1 partial, 2 full
- divisionMode: 0 forbidden, 1 automatic, 2 manual
- divisionState: 0 none, 1 waiting, 2 processing, 3 finished

Amounts are integer minor units. Do not infer a different public enum or change these numeric values.
