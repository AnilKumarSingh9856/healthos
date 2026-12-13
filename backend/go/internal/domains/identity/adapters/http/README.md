# Identity HTTP adapter

**Status:** Planned — README-only

## Responsibility
Expose approved personal identity endpoints.

## What belongs here
handler.go, routes.go, request.go, response.go and tests.

## Design pattern
Thin net/http transport adapter.

## Boundary rules
No auth bypass, no leaking account existence or other people's data. No endpoints until CORE-01 approved.

## Completion evidence
Contract, malformed inputs, unauthorized and session tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
