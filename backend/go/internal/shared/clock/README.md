# Clock abstraction

**Status:** Planned — README-only

## Responsibility
Inject time where domain behavior needs deterministic tests.

## What belongs here
Clock interface and system/fake implementations.

## Design pattern
Dependency inversion.

## Boundary rules
No global mutable clock.

## Completion evidence
Deterministic time and boundary tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
