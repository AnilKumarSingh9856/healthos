# Metrics

**Status:** Planned — README-only

## Responsibility
Bounded operational measurements for API, DB, Kafka and workers.

## What belongs here
Counters, histograms, gauges, scrape/export adapter.

## Design pattern
Instrumentation with stable low-cardinality labels.

## Boundary rules
No patient IDs, raw tenant IDs, credentials or content in labels.

## Completion evidence
Metric semantics, bounded cardinality and failure signals.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
