# Technical platform

**Status:** Mixed — existing source plus planned structure

## Responsibility
Cross-cutting infrastructure with no product-specific business policies.

## What belongs here
Config, database, HTTP, event delivery, security, observability and external transport adapters.

## Design pattern
Infrastructure adapters and narrow interfaces.

## Boundary rules
Platform must not import domain internals; do not move business logic here for convenience.

## Completion evidence
Package tests, dependency direction, integration and failure-mode verification.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
