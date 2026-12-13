# AI orchestration and governance

**Status:** Planned — README-only

## Responsibility
Go business boundary for approved AI capabilities; model execution remains separate.

## What belongs here
Scoped tools, approvals and AI configuration/governance metadata.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No direct unrestricted model DB access; no autonomous diagnosis/prescribing; separate AI safety review.

## Completion evidence
Prompt-injection, tool authorization, approval and privacy tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
