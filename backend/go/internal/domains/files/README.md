# Files

**Status:** Planned — README-only

## Responsibility
Business file metadata, ownership and access lifecycle.

## What belongs here
Authorized file metadata and quarantine state; storage adapter is separate.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No public objects, raw secrets or unscanned downloads.

## Completion evidence
Ownership, quarantine and access-revocation tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
