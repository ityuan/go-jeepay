# Configuration

The local environment variable template is local.env.example. Copy it to a local .env file and replace all development credentials.

The current bootstrap applications only consume HTTP_PORT. Database and broker configuration is defined for the next wiring increment; no business handler currently connects to those dependencies.

Production secrets must be injected by a secret manager and must never be committed to this repository.
