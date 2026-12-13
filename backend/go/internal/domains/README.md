# Business domains

**Status:** Planned — README-only

## Responsibility
Group cohesive business capabilities into ownership boundaries, not separately deployed microservices.

## What belongs here
Domain folders below; the approved private specification governs exact module order and scope. Names are proposed architecture reservations, not a public module register.

## Design pattern
Domain-first modular monolith, pragmatic DDD and ports/adapters.

## Boundary rules
Each context owns its rules and data; communicate through reviewed application contracts/events, not another context's private tables. Do not create Go code before its gate.

## Completion evidence
Module contract, unit and integration tests, permission/tenant checks, architecture review.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
