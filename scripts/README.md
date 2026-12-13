# Developer scripts

**Status:** Existing source — verification incomplete

## Responsibility
Repeatable local engineering and verification tasks.

## What belongs here
Secret generation, Kafka and delivery verification; future scoped scripts.

## Design pattern
Idempotent automation and fail-fast shell.

## Boundary rules
No destructive volume cleanup or credential output; no system changes without approval.

## Completion evidence
Shell syntax, negative cases and actual runtime checks.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
