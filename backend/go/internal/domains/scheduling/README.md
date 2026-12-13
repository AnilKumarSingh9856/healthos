# Scheduling

**Status:** Planned — README-only

## Responsibility
Availability, capacity and appointments.

## What belongs here
Slot and booking lifecycle; scheduling rules.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Maintain transactional capacity invariants; no payment authority.

## Completion evidence
Concurrent booking, reschedule, cancellation and timezone tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
