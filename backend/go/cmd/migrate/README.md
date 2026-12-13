# Migration command

**Status:** Planned — README-only

## Responsibility
Reserved executable for explicit schema change and verification if migration tooling ADR selects it.

## What belongs here
Command flags, selected tool adapter, exit codes; current SQL runner remains in infrastructure/postgres.

## Design pattern
Separate privileged migration job.

## Boundary rules
Do not run production migrations from the API. No destructive down migration by default. No competing migration history.

## Completion evidence
Migration checksum, concurrency, forward/backward compatibility and recovery rehearsal.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
