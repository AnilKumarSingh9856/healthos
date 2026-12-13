# Transactional inbox

**Status:** Planned — README-only

## Responsibility
Deduplicate events and commit business effects before offsets.

## What belongs here
repository.go, consumer.go, quarantine.go and tests.

## Design pattern
Transactional inbox and idempotent consumer.

## Boundary rules
Scope idempotency to consumer/event identity; detect conflicting payloads; avoid raw sensitive payload in quarantine.

## Completion evidence
Duplicate/replay, conflicting events and offset-after-commit checks.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
