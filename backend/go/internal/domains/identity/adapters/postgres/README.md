# Identity PostgreSQL adapter

**Status:** CORE-01 development implementation authorized.

## Responsibility
Persist users, immutable public IDs, exact identity mappings, profile/contact metadata, lifecycle state and identity-bound session metadata.

## What belongs here
user_repository.go, session_repository.go and tests when approved.

## Design pattern
Repository adapter and transactional invariants.

## Boundary rules
No raw passwords, bearer tokens or patient chart merges. Use control-plane scoped runtime role. Translate no-row, named uniqueness collisions, optimistic-concurrency conflicts, dependency, context cancellation and timeout failures to stable application errors here; never return raw PostgreSQL errors to HTTP callers. Keep SQL and migration/backfill details here; never grant unrestricted updates or deletes.

## Completion evidence
Concurrent mapping, uniqueness, rollback, access checks and typed failure translation.

Reconcile against approved private requirements before declaring CORE-01 complete. Keep private requirements out of public Git; Build 00 production and release gates remain open.
