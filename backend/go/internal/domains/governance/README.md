# Platform governance

**Status:** Planned — README-only

## Responsibility
Cross-cutting business administration, entitlements, provisioning and policy lifecycle.

## What belongs here
Platform business controls and safe lifecycle operations.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No access bypass; split bounded subcontexts when approved.

## Completion evidence
Entitlement, provisioning, policy and operational safety tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
