# Universal Identity

**Status:** CORE-01 development implementation authorized; see [design](../../../../../docs/architecture/core-01-universal-identity.md).

## Responsibility
Stable person identity and account lifecycle; immutable internal UUID (new UUIDv7, legacy UUIDv4) and public user identifier; profile/contact data; integration with an approved identity solution.

## What belongs here
Permanent internal UUIDs, public user ID, exact issuer/subject mapping, profiles, internal contact verification provenance and identity-bound personal sessions.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Do not implement credentials or custom auth protocols; no tenant memberships or patient chart merges. Development implementation must use synthetic data. Build 00 production and release gates remain open.

## Completion evidence
Uniqueness, verified sign-in, session revocation, concurrency and negative authorization.

Reconcile against approved private requirements before declaring CORE-01 complete. Keep private requirements out of public Git.
