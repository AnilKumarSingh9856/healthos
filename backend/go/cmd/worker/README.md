# Worker command

**Status:** Existing source — verification incomplete

## Responsibility
Separate background process for durable jobs and event delivery; current main contains loops.

## What belongs here
main.go; delegate orchestration to bootstrap and processing to platform worker.

## Design pattern
Process boundary, cancellation and bounded retries.

## Boundary rules
Never acknowledge an event before durable processing; do not place product workflow logic in main.

## Completion evidence
Build, cancellation, broker outage, restart, duplicate and poison-event tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
