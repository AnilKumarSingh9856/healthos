# Workflow automation

**Status:** Planned — README-only

## Responsibility
Durable business workflow orchestration.

## What belongs here
Approved rules, tasks, approvals and workflow state.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
No unsafe clinical automation; no unbounded retries.

## Completion evidence
State machine, retry, cancellation and approval tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
