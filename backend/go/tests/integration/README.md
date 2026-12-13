# Integration tests

**Status:** Planned — README-only

## Responsibility
Exercise real PostgreSQL/Kafka and cross-package flows.

## What belongs here
Compose/testcontainer harness and integration tests.

## Design pattern
Real dependencies and isolated fixtures.

## Boundary rules
No production credentials or shared destructive cleanup.

## Completion evidence
Transactions, persistence, retry, replay and recovery.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
