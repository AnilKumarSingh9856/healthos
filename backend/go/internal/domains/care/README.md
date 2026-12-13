# Care delivery operations

**Status:** Planned — README-only

## Responsibility
Organization-specific care delivery coordination.

## What belongs here
Operational workflows for care settings; split subcontexts by approved module needs.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Do not duplicate shared patient, clinical, scheduling or identity ownership.

## Completion evidence
Workflow and role-scoped operational tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
