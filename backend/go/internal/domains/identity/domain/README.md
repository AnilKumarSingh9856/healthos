# Universal Identity — domain

**Status:** CORE-01 development implementation authorized.

## Responsibility
Own universal identity business invariants, identifier/contact value objects and account lifecycle transitions.

## What belongs here
User, UserIdentity, UserProfile, UserContact and ApplicationSession models; identity/contact normalization; public identifier invariants; domain errors and lifecycle policies.

## Design pattern
Domain model, value objects and explicit state transitions.

## Boundary rules
Do not implement credentials or custom auth protocols; no tenant memberships or patient chart merges. No HTTP, pgx, Kafka, provider SDK or other domain's private implementation imports. Build 00 production and release gates remain open.

## Completion evidence
Uniqueness, verified sign-in, session revocation, concurrency and negative authorization. Pure domain unit tests first.

Reconcile against approved private requirements before declaring CORE-01 complete. Keep private requirements out of public Git.
