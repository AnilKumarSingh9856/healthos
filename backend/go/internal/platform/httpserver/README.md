# HTTP server (net/http + Chi)

**Status:** Mixed — existing source plus planned structure

## Responsibility
Own net/http server setup and transport concerns; current router.go implements health/readiness.

## What belongs here
server.go, lifecycle.go, router/, middleware/, handlers/, response/ and tests.

## Design pattern
Standard http.Handler composition with Chi routing.

## Boundary rules
Chi v5 is restricted to HTTP transport; no Echo; business handlers live in owning domains; preserve current endpoints. Generate request correlation IDs at the server boundary. Use `response` for standard API envelopes/status mapping, while redirects, downloads/streams, HEAD and 204 retain protocol semantics.

## Completion evidence
HTTP contract, timeouts, shutdown and security header tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Keep handlers thin, validate request structs with the shared Validator v10 adapter, and never leak internal/provider/database details. Follow the approved private product requirements and Build 00 gates before adding implementation.
