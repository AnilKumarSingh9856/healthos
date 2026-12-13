# Communication

**Status:** Planned — README-only

## Responsibility
Business messaging and communication lifecycle.

## What belongs here
Conversations, notifications and channel orchestration.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Provider transport is platform/integration; enforce participants and minimized content.

## Completion evidence
Participant authorization, delivery and reconnect tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.

## Notification direction (ADR 0009)
Reserve notification orchestration as a bounded submodule of communication. Own templates and their versions, preferences, permitted recipients, schedules, channel selection, in-app inbox and delivery state. Reuse PostgreSQL, Kafka and the existing worker; do not introduce Novu or a separate notification engine deployment initially. Keycloak owns authentication action emails and credential flows. Minimize sensitive content in external notifications; require authorized portal access for sensitive results. Clinical emergency alerting is a separate reviewed reliability and escalation concern. No notification product code before its approved module gate.
