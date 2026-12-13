# Backend test suites

**Status:** Planned — README-only

## Responsibility
Cross-package tests; keep ordinary unit tests next to source.

## What belongs here
Integration, contract, security, performance and testkit.

## Design pattern
Test pyramid, real dependency checks for invariants.

## Boundary rules
Synthetic fixtures only; never target real environments; deterministic cleanup.

## Completion evidence
Repeatable test runs in CI, actual command results, failures recorded.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
