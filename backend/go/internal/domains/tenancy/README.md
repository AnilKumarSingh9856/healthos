# Tenancy

**Status:** Planned — README-only

## Responsibility
Tenant lifecycle, placement and isolation metadata.

## What belongs here
Tenant registry and trusted placement/context interfaces.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Do not confuse tenants with legal organizations or trust incoming tenant selectors.

## Completion evidence
Placement fencing, cross-tenant denial and lifecycle tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
