# Worker execution

**Status:** Planned — README-only

## Responsibility
Coordinate worker tasks, cancellation, bounded concurrency and shutdown.

## What belongs here
runner.go, publisher.go, consumer.go and tests; existing loops currently in cmd/worker.

## Design pattern
Worker orchestration and lifecycle.

## Boundary rules
No domain rules; dispatch to explicit application handlers; no unbounded retries or goroutines.

## Completion evidence
Stop/restart, cancellation, backpressure and failure isolation.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
