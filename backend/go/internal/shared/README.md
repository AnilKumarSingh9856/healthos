# Shared narrow primitives

**Status:** Planned — README-only

## Responsibility
Small, stable and truly cross-domain types.

## What belongs here
Application errors, event envelope metadata, pagination, clock/ID abstractions only when reused.

## Design pattern
Shared kernel kept deliberately small.

## Boundary rules
No database, HTTP, domain imports, universal model base or generic utilities dumping ground.

## Completion evidence
Unit tests and import-boundary checks.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
