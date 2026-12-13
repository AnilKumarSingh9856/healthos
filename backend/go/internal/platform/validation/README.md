# Reusable boundary validation

**Status:** Planned — README-only

## Responsibility
Small technical validation helpers shared by multiple adapters.

## What belongs here
Field parsing, bounds and validation result mapping.

## Design pattern
Use go-playground/validator v10 for boundary structs and map errors safely; domain owns invariants and authorization.

## Boundary rules
No catch-all business rules or generic utils dump.

## Completion evidence
Invalid inputs, limits and fuzz tests where useful.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
