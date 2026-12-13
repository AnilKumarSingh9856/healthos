# Application bootstrap

**Status:** Planned — README-only

## Responsibility
Compose API and worker processes; centralize typed construction and cleanup.

## What belongs here
api.go, worker.go, lifecycle.go; constructors, shutdown hooks and startup ordering.

## Design pattern
Explicit constructor dependency injection and composition root.

## Boundary rules
Only bootstrap wires concrete implementations. No global service locator or passing an all-powerful server object.

## Completion evidence
Startup failure cleanup, cancellation, dependency order and shutdown tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
