# Pharmacy operations

**Status:** Planned — README-only

## Responsibility
Pharmacy-specific workflow ownership.

## What belongs here
Dispensing and pharmacy operational workflows.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Only authorized records and qualified workflows; avoid duplicating prescription ownership.

## Completion evidence
Dispense state, inventory coordination and safety tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
