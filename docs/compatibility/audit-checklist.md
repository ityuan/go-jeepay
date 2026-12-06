# Jeepay compatibility audit checklist

Compatibility is not assumed from example routes. Pin the exact source revisions before implementation.

## Source baseline
- [ ] Record Jeepay backend repository URL, branch and commit SHA.
- [ ] Record Jeepay UI repository URL, branch and commit SHA.
- [ ] Record enabled commercial plugins and separately supplied channel adapters.
- [ ] Record the production database schema version.

## API inventory
- [ ] Scan every controller and route.
- [ ] Capture HTTP method, path, content type, auth, request fields and response shape.
- [ ] Capture business error codes, pagination, null/empty behavior and date formats.
- [ ] Capture file upload/download and cashier redirects.
- [ ] Capture merchant OpenAPI signing and callback acknowledgement rules.
- [ ] Build golden request/response fixtures from the Java implementation.

## Domain inventory
- [ ] Payment and refund state enums and transition rules.
- [ ] Transfer, division, close/cancel and reconciliation behavior.
- [ ] Fee calculation precision and rounding.
- [ ] Idempotency keys and unique constraints.
- [ ] Scheduled jobs and notification retry policy.
- [ ] Provider-specific request/response mapping and callback verification.

## Acceptance
A route is compatible only after the Go implementation passes the golden fixture and original UI end-to-end test. Never infer missing behavior from route names or documentation examples.
