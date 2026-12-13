# Identity PostgreSQL adapter

**Status:** Planned — README-only

## Responsibility
Persist approved identity mappings and session metadata.

## What belongs here
user_repository.go, session_repository.go and tests when approved.

## Design pattern
Repository adapter and transactional invariants.

## Boundary rules
No raw passwords, bearer tokens or patient chart merges. Use control-plane scoped runtime role.

## Completion evidence
Concurrent mapping, uniqueness, rollback and access checks.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
