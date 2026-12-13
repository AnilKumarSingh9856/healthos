# Tenant-plane migrations

**Status:** Existing source — verification incomplete

## Responsibility
Schema evolution for tenant-scoped operations and current synthetic isolation fixture.

## What belongs here
Numbered SQL files with tenant-scoped composite keys, explicit grants and RLS where required.

## Design pattern
Versioned migrations and defense-in-depth isolation.

## Boundary rules
Nonowner app role, FORCE RLS where appropriate, trusted transaction context. No unchecked cross-tenant queries.

## Completion evidence
Two-tenant isolation, missing context, constraints and recovery tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
