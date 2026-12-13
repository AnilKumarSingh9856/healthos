# Application errors

**Status:** Planned — README-only

## Responsibility
Stable semantic error categories independent of HTTP and SQL.

## What belongs here
Error codes, wrapping and classification.

## Design pattern
Typed errors and errors.Is/As.

## Boundary rules
Never carry secrets or raw clinical data; map transport status in response adapter.

## Completion evidence
Error matching, wrapping and safe mapping tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
