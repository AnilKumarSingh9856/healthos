# Identifier helpers

**Status:** Implemented for shared UUIDv4, UUIDv7 and public-ID generation, validation, and search normalization.

## Responsibility
Generate and validate opaque identifiers using maintained or standard-library primitives.

## What belongs here
UUIDv4 generation, UUIDv7 generation for new user accounts, approved public resource prefixes, canonical public-ID generation/validation, and explicit tolerant search normalization.

## Design pattern
Value objects and secure randomness.

## Boundary rules
No bespoke cryptography or embedding personal information.

## Completion evidence
Cryptographic-random error handling, format, prefix, invalid input, grouped search normalization, UUIDv4 regression tests and concurrent UUIDv7 generation tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
