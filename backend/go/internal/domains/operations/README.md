# Shared business operations

**Status:** Planned — README-only

## Responsibility
General operational resource workflows.

## What belongs here
Inventory, procurement, workforce, facilities and customer operations; split bounded contexts on implementation.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No unrelated shared database access or duplication of clinical ownership.

## Completion evidence
Resource invariants, access and concurrency tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
