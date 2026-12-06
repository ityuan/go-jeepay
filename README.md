# Go-Jeepay

Go implementation of the Jeepay aggregation payment platform.

> Architecture baseline: V1.0. This repository is being bootstrapped from an empty repository. The initial implementation focuses on the four-application monorepo, shared infrastructure contracts, local development, and migration foundations. It is **not production-ready for real-money traffic** until the compatibility, payment-state, channel, reconciliation, security, and failure-recovery work described in `docs/` is complete.

## Architecture

Four independently deployable applications:

| Application | Responsibility | Default HTTP port |
| --- | --- | ---: |
| `admin-app` | Admin/merchant APIs, IAM, merchant and channel configuration | 9217 |
| `payment-app` | Payment, refund, transfer, division, cashier, transaction state | 9216 |
| `channel-app` | Provider adapters, credential handling, callback verification | 9219 |
| `async-app` | Merchant notifications, polling, scheduling, compensation | 9220 |

Technology baseline:

- Go and go-zero
- MySQL 8 and Redis
- gRPC/Protobuf for service-to-service contracts
- RabbitMQ as the default broker; Redis Streams as an alternative driver
- Transactional Outbox + consumer Inbox/idempotency
- Docker Compose for local development; Kubernetes as a later deployment target

The original Jeepay UI and external API contracts are compatibility targets. They must be verified against a pinned upstream commit and golden request/response fixtures before claiming compatibility.

## Repository layout

```text
apps/       Four deployable applications
pkg/        Shared infrastructure and domain primitives
proto/      Versioned gRPC contracts
migrations/ Database migrations by data owner
configs/    Local configuration examples
deploy/     Compose, gateway and container assets
docs/       Architecture, decisions and implementation plan
tests/      Compatibility, integration and end-to-end tests
```

## Quick start

Requirements: Go 1.23+, Docker and Docker Compose.

```bash
make test
make build
docker compose -f deploy/compose/docker-compose.yml up --build
```

The first bootstrap increment provides health endpoints and infrastructure contracts. Business endpoints are intentionally not stubbed as successful payment operations.

## Important safety boundary

Do not route production payment traffic to this repository until all of the following are complete:

1. API and database compatibility inventory against the selected Jeepay source revision.
2. Payment/refund state machine and idempotency integration tests.
3. Channel callback authentication and reconciliation tests.
4. Outbox/Inbox transactional and crash-recovery tests.
5. Security review, operational monitoring, backups and rollback rehearsal.

See [docs/architecture/overview.md](docs/architecture/overview.md) and [docs/roadmap.md](docs/roadmap.md).
