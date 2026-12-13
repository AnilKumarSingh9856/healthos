# Authorization

**Status:** Planned — README-only

## Responsibility
Business access policy and resource-level decisions.

## What belongs here
Role/permission assignments, policy evaluation and resource relationships.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Deny by default; authentication is not authorization; no universal PHI superuser.

## Completion evidence
Matrix, negative, revocation and cross-tenant policy tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
