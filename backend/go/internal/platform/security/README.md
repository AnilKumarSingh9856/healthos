# Technical security mechanisms

**Status:** Planned — README-only

## Responsibility
Approved token/session verification primitives, secrets integration and trusted request context.

## What belongs here
Narrow verifier ports, safe secret handling, policy plumbing; no product identity rules.

## Design pattern
Defense in depth, deny by default and maintained standards.

## Boundary rules
No homemade crypto or auth protocol. Product authorization belongs in owning domain; no caller-selected tenant context.

## Completion evidence
Threat review, negative tests, dependency/security review.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
