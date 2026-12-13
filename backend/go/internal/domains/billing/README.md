# Billing

**Status:** Planned — README-only

## Responsibility
Invoices, charges and financial documents.

## What belongs here
Billing lifecycle, adjustments and reconciliation.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No browser-authoritative payment success; preserve financial history.

## Completion evidence
Money precision, idempotency, invoice invariants.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
