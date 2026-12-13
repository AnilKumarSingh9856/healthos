# Structured logging

**Status:** Planned — README-only; Zerolog approved, current entry points still use slog.

## Responsibility
Own construction and contextual enrichment of operational loggers. Use Zerolog behind explicit constructor dependencies; no global mutable logging configuration.

## What belongs here
logger.go, context.go, redaction.go and tests. Configure level, timestamps and service/environment fields. Use allowlisted safe correlation fields.

## Pattern and restrictions
Structured logging, dependency injection and redaction at source. Never log passwords, tokens, medical records, raw request bodies or connection strings. Operational logs are not clinical/security audit records.

## Completion evidence
Tests for levels, JSON fields, server-generated request correlation, safe error mapping and sensitive-data omission. Attach only allowlisted diagnostic stages and correlation IDs; never log raw wrapped errors from dependencies. Refactor API and worker logging together and verify shutdown behavior.
