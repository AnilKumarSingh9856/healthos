# Clinical records

**Status:** Planned — README-only

## Responsibility
Clinical encounter and record lifecycle.

## What belongs here
Clinical notes, versioned records and approved clinical workflows.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Qualified clinical authority; no silent overwrite of signed records or autonomous diagnosis.

## Completion evidence
Clinical acceptance, provenance, versioning and access tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
