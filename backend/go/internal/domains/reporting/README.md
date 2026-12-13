# Reporting and analytics

**Status:** Planned — README-only

## Responsibility
Authorized read models, reporting and aggregates.

## What belongs here
Reporting queries and projections; separate from transactional source of truth.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No broad cross-tenant or patient-level exports by default.

## Completion evidence
Freshness, aggregate accuracy and access tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
