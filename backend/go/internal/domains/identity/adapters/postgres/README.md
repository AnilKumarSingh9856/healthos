# Identity PostgreSQL adapter

**Status:** CORE-01 development implementation authorized.

## Responsibility
Persist approved identity mappings and session metadata.

## What belongs here
user_repository.go, session_repository.go and tests when approved.

## Design pattern
Repository adapter and transactional invariants.

## Boundary rules
No raw passwords, bearer tokens or patient chart merges. Use control-plane scoped runtime role. Translate no-row, uniqueness, dependency, context cancellation and timeout failures to stable application errors here; never return raw PostgreSQL errors to HTTP callers.

## Completion evidence
Concurrent mapping, uniqueness, rollback, access checks and typed failure translation.

Reconcile against approved private requirements before declaring CORE-01 complete. Keep private requirements out of public Git; Build 00 production and release gates remain open.
