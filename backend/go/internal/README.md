# Private Go packages

**Status:** Mixed — existing source plus planned structure

## Responsibility
Private implementation of bootstrap, platform, shared primitives and bounded business contexts.

## What belongs here
Go packages under these boundaries.

## Design pattern
Go internal visibility plus domain-first organization.

## Boundary rules
Dependencies: bootstrap wires; adapters call application; application calls domain/ports; domain has no infrastructure dependency. Avoid cyclic imports.

## Completion evidence
Architecture import checks, compile and unit tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
