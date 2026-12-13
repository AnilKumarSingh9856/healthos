# Security tests

**Status:** Planned — README-only

## Responsibility
Verify trust boundaries and adversarial failures.

## What belongs here
Authorization, tenant isolation, redaction and token/session negative tests once approved.

## Design pattern
Negative and abuse-case testing.

## Boundary rules
Use synthetic data; never bypass runtime policy for convenience.

## Completion evidence
Denied access, missing context and no secret leakage.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
