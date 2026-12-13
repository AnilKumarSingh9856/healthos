# Object storage adapter

**Status:** Planned — README-only

## Responsibility
Private file object operations once approved.

## What belongs here
Storage interface adapters, upload/download, quarantine integration.

## Design pattern
Provider adapter and private-by-default access.

## Boundary rules
No direct public buckets or real records in tests; domain owns file access decisions.

## Completion evidence
Access denial, integrity, size limits, quarantine and deletion checks.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
