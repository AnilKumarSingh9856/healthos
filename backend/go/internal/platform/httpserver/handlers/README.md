# Infrastructure HTTP handlers

**Status:** Planned — README-only

## Responsibility
Liveness, readiness and other reviewed system endpoints.

## What belongs here
health.go, readiness.go and tests.

## Design pattern
Thin transport adapter.

## Boundary rules
Liveness not dependent on external services; readiness reflects necessary dependencies; no DSN, stack trace or sensitive values.

## Completion evidence
Success/failure and safe error body tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
