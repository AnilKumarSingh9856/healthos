# AI orchestration and governance — application

**Status:** Planned — README-only

## Responsibility
Coordinate approved ai orchestration and governance use cases.

## What belongs here
Use cases, narrowly defined ports, input/output types and tests. Prefer use-case-specific names over a giant service.

## Design pattern
Application service, dependency inversion and explicit transaction boundaries.

## Boundary rules
Depend on domain and small stable primitives; declare needed ports here. Do not import concrete adapters or accept untrusted context as authorization.

## Completion evidence
Prompt-injection, tool authorization, approval and privacy tests. Test use cases with fakes and integration fixtures.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
