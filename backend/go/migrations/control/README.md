# Control-plane migrations

**Status:** Existing source — verification incomplete

## Responsibility
Schema evolution for control-plane metadata and current synthetic delivery fixtures.

## What belongs here
Numbered SQL files; future approved identity/tenant metadata as assigned.

## Design pattern
Versioned migrations; separate owner and runtime privileges.

## Boundary rules
No clinical records; explicit grants and no application superuser.

## Completion evidence
Apply, verify, rollback/recovery and cross-plane denial.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
