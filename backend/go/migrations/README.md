# Database migrations

**Status:** Existing source — verification incomplete

## Responsibility
Versioned schema changes, separated by database plane.

## What belongs here
control and tenant SQL migrations; current runner in infrastructure/postgres.

## Design pattern
Forward versioned transactional migrations with checksums.

## Boundary rules
Never edit applied migrations; use explicit reviewed grants and recovery plan. No production migration in API startup.

## Completion evidence
Fresh install, reapply, checksum mismatch, rollback/recovery and privilege tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
