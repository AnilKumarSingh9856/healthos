# Message transport

**Status:** Planned — README-only

## Responsibility
Broker-facing technical interfaces and transport configuration.

## What belongs here
Publisher/consumer transport abstractions where needed; kafka implementation.

## Design pattern
Ports and adapters; at-least-once transport.

## Boundary rules
Do not decide business workflows or authorization in transport; never expose broker directly to clients.

## Completion evidence
Contract, bounded timeout, acknowledgement and recovery tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
