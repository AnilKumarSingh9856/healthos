# Integrations

**Status:** Planned — README-only

## Responsibility
External connector and webhook business lifecycle.

## What belongs here
Connector registry, scoped connections and integration policies.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Provider secrets outside source; no direct trust in webhooks.

## Completion evidence
Signature, replay, isolation and recovery tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.

## Provider ownership and cost policy (ADR 0009)
Support tenant-owned provider accounts and optionally HealthOS-managed connections subject to provider eligibility and terms. Record account ownership, scopes, billing responsibility, permitted channels, secret references, verification status and revocation. Use per-tenant metering, quotas, approved spend limits and reconciliation for managed usage. Never use one tenant's credentials for another; no silent fallback to a billable account. Review provider licensing, data processing, recurring costs and exit path before activating any integration. Do not store raw credentials in source, logs or events.
