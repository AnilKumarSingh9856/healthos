# Observability

The API and worker use structured logging. Metrics and tracing are planned.

## Responsibility
Structured logs, metrics, trace propagation and runtime instrumentation.

## What belongs here
The logging package uses Zerolog. Metrics and tracing have separate reserved directories.

## Design pattern
Vendor-neutral instrumentation and correlation.

## Boundary rules
Do not emit PHI, passwords, tokens or raw requests; avoid high-cardinality user/tenant labels.

## Completion evidence
Redaction, trace propagation, metrics and failure-path tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
