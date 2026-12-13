# API command

**Status:** Existing source — verification incomplete

## Responsibility
HTTP API process entry point; current main also initializes pools and HTTP server.

## What belongs here
main.go; delegate configuration and resource wiring to internal/bootstrap.

## Design pattern
Thin composition root and graceful shutdown.

## Boundary rules
Preserve current health/readiness contract while moving initialization; no direct domain decisions.

## Completion evidence
Executable smoke, startup errors, signal shutdown, health/readiness and no credential leakage.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
