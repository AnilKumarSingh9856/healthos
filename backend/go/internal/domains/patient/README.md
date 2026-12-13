# Patient

**Status:** Planned — README-only

## Responsibility
Tenant-scoped patient registration and authorized representation.

## What belongs here
Patient identity links, demographic records and representative relationships.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Patient record identity is not global login identity; protect sensitive data.

## Completion evidence
Duplicate handling, representative authorization and tenant isolation.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
