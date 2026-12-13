# Kafka adapter

**Status:** Planned — README-only

## Responsibility
Maintained franz-go client configuration and producer/consumer lifecycle.

## What belongs here
producer.go, consumer.go, config.go, offsets.go and tests.

## Design pattern
Adapter, explicit acknowledgements, bounded cancellation.

## Boundary rules
Use controlled topics and consumer groups; no auto-create, no sensitive data payloads. Production requires TLS/auth/ACLs and reviewed settings.

## Completion evidence
Broker integration, rebalances, duplicate delivery and failure tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
