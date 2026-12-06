# channel-app internal modules

Owns provider adapters, provider credential access, provider-specific request/response mapping and callback authentication/persistence.

Channel adapters report outcomes to payment-app. They must not write payment/refund aggregates. Persist a callback before acknowledging it according to the provider protocol, then emit a versioned event.

Suggested packages: adapter, registry, capability, callback, credential and rpc.
