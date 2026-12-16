# Typed runtime configuration

Implemented in `config.go` with unit tests. Set `HEALTHOS_LOAD_DOTENV=1` only for local development. File values are scoped to the configuration object. Containers and test processes reject dotenv loading, and production runtime is disabled.

## Responsibility
Configuration for API, worker and migration processes; environment and file-based secret loading.

## What belongs here
config.go, api.go, worker.go, validation.go, *_test.go; no actual credentials.

## Design pattern
Typed immutable configuration using Koanf v2 and Validator v10, with explicit Godotenv loading only for opt-in local runs. Runtime environment overrides local file values; mounted secrets supply credentials. No unconditional autoload.

## Boundary rules
No hard-coded production endpoints, insecure fallback or global mutable config. Redact secrets.

## Completion evidence
Table-driven tests for missing, invalid and development-only configuration.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
