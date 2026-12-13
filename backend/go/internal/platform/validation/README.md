# Reusable boundary validation

**Status:** Implemented — shared Validator v10 adapter

## Responsibility
Small technical validation helpers shared by transport/configuration boundaries.

## What belongs here
The configured Validator v10 instance and reusable struct validation. Safe field-level response mapping belongs in `httpserver/response`.

## Design pattern
Use go-playground/validator v10 for boundary structs; the domain owns invariants and authorization.

## Boundary rules
No catch-all business rules or generic utils dump.

## Completion evidence
Invalid inputs, limits, safe field messages and fuzz tests where useful.

Never turn boundary validation into a substitute for application authorization or domain invariants. Follow the approved private product requirements and Build 00 gates.
