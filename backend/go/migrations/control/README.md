# Control-plane migrations

**Status:** Existing source — verification incomplete

## Responsibility
Schema evolution for control-plane metadata and current synthetic delivery fixtures.

## What belongs here
Numbered SQL files; additive CORE-01 migrations `0005_identity_identifiers` and `0006_nullable_family_name` preserve existing UUIDs and email columns while adding public IDs, lifecycle/profile metadata, contacts, safe session identity mapping, and optional family names.

## Design pattern
Versioned migrations; separate owner and runtime privileges. Take and verify a backup before applying the identity backfill, then verify uniqueness, contact provenance, session invalidation and runtime grants.

## Boundary rules
No clinical records; explicit grants and no application superuser.

## Completion evidence
Apply, verify, rollback/recovery and cross-plane denial.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
