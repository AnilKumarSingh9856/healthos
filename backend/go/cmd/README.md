# Executable entry points

**Status:** Mixed — existing source plus planned structure

## Responsibility
Process entry points only; no business rules.

## What belongs here
api, worker and planned migrate commands.

## Design pattern
Composition root delegates to bootstrap; signal handling and exit codes at process boundary.

## Boundary rules
No SQL, HTTP route registration, provider construction or domain rules in main once refactored.

## Completion evidence
Build every command; startup, failure and graceful shutdown tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
