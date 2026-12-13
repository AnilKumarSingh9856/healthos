# Shared narrow primitives

**Status:** Mixed — shared application errors implemented; remaining entries are reserved

## Responsibility
Small, stable and truly cross-domain types.

## What belongs here
Application errors, event envelope metadata, pagination, clock/ID abstractions only when reused. `apperror` owns stable error codes, safe client messages, wrapping and error classification; HTTP status mapping belongs in the platform response adapter.

## Design pattern
Shared kernel kept deliberately small.

## Boundary rules
No database, HTTP, domain imports, universal model base or generic utilities dumping ground.

## Completion evidence
Unit tests and import-boundary checks.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Keep shared errors independent of HTTP, SQL and provider SDKs. Follow the approved private product requirements and Build 00 gates before adding implementation.
