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
