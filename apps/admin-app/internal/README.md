# admin-app internal modules

Owns manager and merchant-facing APIs, IAM, merchant/service-provider/application records, channel configuration and report read models.

The app is the authoritative writer for management/configuration data. Payment and channel services consume versioned configuration events or call the relevant internal RPC; they must not update admin-app tables directly.

Suggested packages: api/manager, api/merchant, iam, merchant, config, report, rpc and svc.
