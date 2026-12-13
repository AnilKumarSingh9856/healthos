# Backend

**Status:** Mixed — existing source plus planned structure

## Responsibility
Language-specific backend implementations; Go owns transactional product behavior.

## What belongs here
Go service code, build entry points and language-local tooling.

## Design pattern
Polyglot monorepo with explicit runtime ownership.

## Boundary rules
No frontend or confidential product documents; do not create another runtime merely to share utilities.

## Completion evidence
Each runtime has a reproducible build, version lock, tests and reviewed contract.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
