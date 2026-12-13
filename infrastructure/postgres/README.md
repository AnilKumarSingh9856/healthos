# PostgreSQL operations

**Status:** Existing source — verification incomplete

## Responsibility
Development provisioning and migration/verification tools.

## What belongs here
Existing scripts and SQL, role checks and RLS probes.

## Design pattern
Least-privilege provisioning and explicit migration jobs.

## Boundary rules
No real credentials or destructive defaults; preserve existing volumes.

## Completion evidence
Run permission, migration and isolation checks.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
