# Integration tests

**Status:** CORE-01 integration verification in progress.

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

Use dedicated synthetic fixtures and explicit environment-provided local test connection settings. Do not run against production or shared destructive data. Build 00 production and release gates remain open.
