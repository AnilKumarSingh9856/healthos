# Shared event metadata

**Status:** Planned — README-only

## Responsibility
Minimal approved event envelope and correlation types; distinct from current synthetic event.

## What belongs here
Envelope/version, IDs and validation primitives.

## Design pattern
Versioned contracts.

## Boundary rules
No business payload definitions; no PII/PHI; don't force every mutation to emit an event.

## Completion evidence
Compatibility, invalid schema and serialization tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
