# Database access

**Status:** Mixed — existing source plus planned structure

## Responsibility
Own pgx pool setup, connectivity and transaction mechanics; current pool.go implements local pools.

## What belongs here
pool.go, transactions.go, health.go, tenant_context.go and tests.

## Design pattern
Resource factory, transaction boundary, least-privilege adapters.

## Boundary rules
Runtime roles are nonowners/NOBYPASSRLS; tenant context is transaction-local and derived from trusted authorization. No business queries.

## Completion evidence
Pool/cancellation tests, transaction rollback and adversarial RLS integration.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
