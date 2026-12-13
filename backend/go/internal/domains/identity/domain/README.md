# Universal Identity — domain

**Status:** Planned — README-only

## Responsibility
Own universal identity business invariants and state transitions.

## What belongs here
Entities, value objects, domain errors, policies and colocated unit tests when required.

## Design pattern
Domain model, value objects and explicit state transitions.

## Boundary rules
Do not implement credentials or auth protocols before the identity ADR and Build 00 gate; no tenant memberships or patient chart merges. No HTTP, pgx, Kafka, provider SDK or other domain's private implementation imports.

## Completion evidence
Uniqueness, verified sign-in, session revocation, concurrency and negative authorization. Pure domain unit tests first.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
