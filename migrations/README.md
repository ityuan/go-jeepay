# Database migrations

Migrations are grouped by the application that owns the data. Apply only the migration set for the service database/schema being deployed.

The initial files add Outbox, Inbox and callback-persistence foundations. They do not recreate the legacy Jeepay schema. Legacy schema compatibility and migration ordering must be determined from the pinned Jeepay SQL baseline before production migration.

Never apply a down migration to production financial data without an approved backup and rollback plan.
