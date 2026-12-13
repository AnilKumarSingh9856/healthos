# HTTP response mapping

**Status:** Planned — README-only

## Responsibility
Consistent JSON and safe application-error responses.

## What belongs here
json.go, problem.go and tests.

## Design pattern
RFC 9457-style problem details; transport mapping.

## Boundary rules
Do not expose SQL errors, credentials, internal identifiers or stack traces.

## Completion evidence
Status, content-type, redaction and contract tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
