# Pagination

**Status:** Planned — README-only

## Responsibility
Reusable cursor and bounded limit mechanics.

## What belongs here
Cursor types, bounds, encode/decode where approved.

## Design pattern
Cursor pagination.

## Boundary rules
Domain queries enforce scope and ordering; no raw SQL or sensitive values in cursors.

## Completion evidence
Invalid cursor, boundary and deterministic ordering tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
