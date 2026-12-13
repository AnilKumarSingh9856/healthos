# Tracing

**Status:** Planned — README-only

## Responsibility
Propagation and spans across transport and asynchronous work.

## What belongs here
Trace context adapters; optional reviewed telemetry exporter.

## Design pattern
Distributed trace correlation.

## Boundary rules
Do not put sensitive data in baggage or span attributes; control sampling and access.

## Completion evidence
Propagation, redaction and exporter-failure tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
