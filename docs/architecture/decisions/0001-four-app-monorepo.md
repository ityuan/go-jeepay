# ADR-0001: Four-application Monorepo

- Status: Accepted
- Date: 2026-12-06

## Context

The Go rewrite must retain Jeepay behavior while limiting initial deployment and operational complexity. Payment, channel integration, management and asynchronous delivery have distinct ownership and scaling needs.

## Decision

Use one repository with four deployable applications: admin-app, payment-app, channel-app and async-app. Keep domain modules isolated inside each app. Use gRPC for synchronous cross-app calls and versioned events for asynchronous integration.

## Consequences

- A single CI pipeline can test shared contracts and all applications.
- Each app can be built and scaled independently.
- Data ownership must be explicit even if applications initially share a MySQL cluster.
- A later service split requires an ADR and must not be driven only by package boundaries.
