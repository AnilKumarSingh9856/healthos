# Universal Identity — adapters

**Status:** CORE-01 development implementation authorized.

## Responsibility
Translate external interactions for universal identity into application calls.

## What belongs here
HTTP, PostgreSQL, messaging or external provider subpackages only when the approved use case requires them.

## Design pattern
Inbound/outbound ports and adapters.

## Boundary rules
No business rules in handlers or SQL mapping; no direct writes into another context's tables. Bootstrap supplies concrete implementations.

## Completion evidence
Uniqueness, verified sign-in, session revocation, concurrency and negative authorization. Contract and integration tests per adapter.

Reconcile against approved private requirements before declaring CORE-01 complete. Keep private requirements out of public Git; Build 00 production and release gates remain open.
