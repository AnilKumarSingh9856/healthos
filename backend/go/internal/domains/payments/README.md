# Payments

**Status:** Planned — README-only

## Responsibility
Payment orchestration and provider reconciliation.

## What belongs here
Payment intent/state, refund and webhook processing.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No PAN/CVV; verified provider callbacks and tenant merchant scope.

## Completion evidence
Replay, duplicate, amount/currency and reconciliation tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
