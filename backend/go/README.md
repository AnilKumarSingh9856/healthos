# Go backend

**Status:** Mixed — existing source plus planned structure

## Responsibility
Core transactional modular monolith and separately runnable background worker.

## What belongs here
cmd, internal, migrations, tests, Dockerfile, go.mod and authentic go.sum.

## Design pattern
Domain-first modular monolith; ports and adapters where they clarify responsibility.

## Boundary rules
Native net/http server with Chi v5 routing; PostgreSQL authoritative; Kafka asynchronous. Keycloak is the approved IdP; no RabbitMQ or ZooKeeper. Keep Chi in transport packages; approved config/log/validation libraries in their platform adapters. No new Go module per domain.

## Completion evidence
Go formatting, vet, race, build, vulnerability checks, lockfile, contract and integration gates.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
