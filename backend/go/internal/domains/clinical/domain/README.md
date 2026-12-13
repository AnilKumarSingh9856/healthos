# Clinical records — domain

**Status:** Planned — README-only

## Responsibility
Own clinical records business invariants and state transitions.

## What belongs here
Entities, value objects, domain errors, policies and colocated unit tests when required.

## Design pattern
Domain model, value objects and explicit state transitions.

## Boundary rules
Qualified clinical authority; no silent overwrite of signed records or autonomous diagnosis. No HTTP, pgx, Kafka, provider SDK or other domain's private implementation imports.

## Completion evidence
Clinical acceptance, provenance, versioning and access tests. Pure domain unit tests first.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
