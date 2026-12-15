# Universal Identity — application

**Status:** CORE-01 development implementation authorized.

## Responsibility
Coordinate approved universal identity use cases.

## What belongs here
Use cases for sign-in, identity-bound sessions, own-profile updates, optimistic concurrency and internal lifecycle/revocation operations; narrowly defined ports and tests. Do not expose lifecycle operations through HTTP until an authorization module is approved.

## Design pattern
Application service, dependency inversion and explicit transaction boundaries.

## Boundary rules
Depend on domain and small stable primitives; declare needed ports here. Do not import concrete adapters or accept untrusted context as authorization.
Return typed shared application errors with stable codes and safe messages. Wrap dependency failures without discarding causes; do not import HTTP, Validator, Zerolog or PostgreSQL packages.

## Completion evidence
Uniqueness, verified sign-in, session revocation, concurrency and negative authorization. Test use cases with fakes and integration fixtures.

Reconcile against approved private requirements before declaring CORE-01 complete. Keep private requirements out of public Git; Build 00 production and release gates remain open.
