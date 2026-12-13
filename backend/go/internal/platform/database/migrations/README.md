# Migration integration

**Status:** Planned — README-only

## Responsibility
Reserved location for Go-side migration adapter if selected.

## What belongs here
Migration runner adapter, checksums and tests; SQL stays under backend/go/migrations.

## Design pattern
Adapter over selected maintained migration tooling.

## Boundary rules
Do not create a second SQL source or schema history; retain existing runner until ADR and parity checks.

## Completion evidence
Validate immutable migrations and failure recovery.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
