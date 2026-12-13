# Transactional outbox

**Status:** Planned — README-only

## Responsibility
Persist event intent atomically with the owning business change; claim and publish durable pending events.

## What belongs here
repository.go, publisher.go, lease.go, retry.go, tests.

## Design pattern
Transactional outbox, lease fencing, bounded backoff.

## Boundary rules
No external broker calls inside business transactions. Preserve aggregate ordering/version checks; never delete unacknowledged events.

## Completion evidence
Rollback, publish-before-ack crash, concurrent claims, retry/quarantine and recovery.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
