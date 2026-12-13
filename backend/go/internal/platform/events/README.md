# Existing synthetic event implementation

**Status:** Mixed — existing source plus planned structure

## Responsibility
Current event.go, kafka.go and store.go are development probes, not a product event framework.

## What belongs here
Keep existing source here until refactored; plan move transport, outbox and inbox to their documented packages.

## Design pattern
Transitional adapter and synthetic delivery demonstration.

## Boundary rules
Do not expand this package into a global product event registry; preserve behavior during migration.

## Completion evidence
Replay, offset ordering, rollback, duplicate effect and outage tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
