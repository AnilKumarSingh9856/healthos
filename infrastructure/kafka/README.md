# Kafka operations

**Status:** Planned — README-only

## Responsibility
Reserved location for broker-side operational scripts and configuration; current broker lives in compose.yaml.

## What belongs here
Topic declarations, broker configuration templates and future reviewed security config.

## Design pattern
Declarative topic governance and durable storage.

## Boundary rules
No public broker ports, real events or production secrets; no RabbitMQ/ZooKeeper.

## Completion evidence
Broker health, topic policy, persistence and outage recovery.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
