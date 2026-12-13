# Email transport

**Status:** Planned — README-only

## Responsibility
Development fake email and reviewed provider transport integration.

## What belongs here
Sender adapter, templates if justified, fake provider.

## Design pattern
Provider adapter; durable delivery via approved jobs.

## Boundary rules
No secrets, patient data or real outbound messages in test; business content belongs to domain.

## Completion evidence
Fake delivery, retry, redaction and provider error tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.

## Delivery policy
Prefer fake email for development. Evaluate SMTP or approved managed email delivery by actual deliverability, cost, privacy and operational effort; no vendor selected by this guide. Support tenant-scoped provider connections through approved integration boundaries, not global shared customer credentials. Keycloak owns security-sensitive authentication emails. No real outbound delivery by default.
