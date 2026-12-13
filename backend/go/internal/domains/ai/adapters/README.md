# AI orchestration and governance — adapters

**Status:** Planned — README-only

## Responsibility
Translate external interactions for ai orchestration and governance into application calls.

## What belongs here
HTTP, PostgreSQL, messaging or external provider subpackages only when the approved use case requires them.

## Design pattern
Inbound/outbound ports and adapters.

## Boundary rules
No business rules in handlers or SQL mapping; no direct writes into another context's tables. Bootstrap supplies concrete implementations.

## Completion evidence
Prompt-injection, tool authorization, approval and privacy tests. Contract and integration tests per adapter.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
