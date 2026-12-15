# Infrastructure

**Status:** Mixed — existing source plus planned structure

## Responsibility
Local and eventually approved deployment configuration.

## What belongs here
PostgreSQL, Kafka and approved identity-provider deployment support. ZITADEL replaces the historical Keycloak path under ADR 0010.

## Design pattern
Infrastructure as code and reproducible environments.

## Boundary rules
No secrets or production access configuration; Docker-first, no Kubernetes without ADR.

## Completion evidence
Config validation, runtime checks and security review.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.

## Infrastructure cost gate
ADR 0009 requires demonstrated need, alternatives, total lifecycle cost, license, security/privacy and operational/recovery assessment before introducing any new service, datastore or billable dependency. Reuse the approved baseline first. Preserve security, availability and patient safety. Reserved directories are not permission to deploy services.
