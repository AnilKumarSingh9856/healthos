# Shared HTTP middleware

**Status:** Planned — README-only

## Responsibility
Request ID, recovery, logging, limits, security headers and authenticated context when approved.

## What belongs here
request_id.go, recover.go, logging.go, limits.go, security.go; auth integration after gate.

## Design pattern
Composable net/http middleware.

## Boundary rules
Do not trust client tenant IDs or spoofed proxy headers; no request-body/credential logging; authorization checked per operation.

## Completion evidence
Order, panic recovery, correlation, limits, headers and fail-closed tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
