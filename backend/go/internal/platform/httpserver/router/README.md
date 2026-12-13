# Route assembly

**Status:** Planned — README-only

## Responsibility
Register infrastructure routes and mount explicitly supplied module routes.

## What belongs here
router.go, routes.go, middleware composition and tests.

## Design pattern
Native ServeMux with explicit dependencies.

## Boundary rules
Do not expose routes without reviewed authentication/authorization and versioning. Domain routes live in their HTTP adapters.

## Completion evidence
Method/route behavior, protected route denial and contract parity.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
