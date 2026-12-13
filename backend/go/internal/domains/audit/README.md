# Audit

**Status:** Planned — README-only

## Responsibility
Accountability and provenance.

## What belongs here
Append-only audit semantics, authorized search and export.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No secrets or full clinical payloads in generic audit events.

## Completion evidence
Integrity, actor context, tamper evidence and access tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
