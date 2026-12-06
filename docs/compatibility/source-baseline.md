# Jeepay compatibility source baseline

Pinned public source revisions used for the first V1.0 compatibility audit:

| Component | Repository | Branch | Commit |
|---|---|---|---|
| Backend | https://github.com/jeequan/jeepay | master | e1ac9086d679826bab593f20431b7ecd292eb685 |
| UI | https://github.com/jeequan/jeepay-ui | main | 9c64a11719f2b5231256496dbbfa02d93fb8e16b |

These are audit baselines, not a claim that every optional commercial plugin or deployment-specific customization is included. Re-pin intentionally when upgrading the compatibility target and rerun the golden test suite.

## Confirmed source behavior

- Merchant API requests inherit version, signType, sign, reqTime, mchNo and appId fields.
- The current common signature type is MD5. Signature fields with null values or empty-string values are omitted; each remaining item is rendered as key=value&, items are sorted case-insensitively, then key=<appSecret> is appended and the MD5 digest is uppercased.
- API response envelope fields are code, msg, data and sign. Success is code 0 / SUCCESS; custom business failure is 9999.
- Payment order state values are 0..6; refund order state values are 0..4. See api-inventory.md.
- Legacy amounts are expressed in minor units (CNY fen); the legacy currency example is lowercase cny. The Go domain normalizes currency to uppercase internally and must preserve original wire casing where required.
