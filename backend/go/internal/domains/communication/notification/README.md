# Notification orchestration

Status: planned — README-only; see ADR 0009.

Own the notification lifecycle inside the existing Go modular monolith. Persist durable intent and per-channel state in PostgreSQL; use outbox/inbox and Kafka for asynchronous processing. No new broker, datastore or hosted notification platform. Keep notification semantics independent of SMTP, telecom or push providers. Enforce authorized recipients, preferences, sensitive-content minimization, tenant-scoped templates, connection eligibility and budget controls. Integrate with the existing connector registry rather than duplicating credentials. Do not treat ordinary messages as emergency clinical alerting.

Subdirectories: domain for business rules, application for use cases and ports, adapters for transport/persistence. Complete contract, duplicate-delivery, tenant isolation, retry, uncertain outcome, redaction and cost-control tests at the approved module gate.
