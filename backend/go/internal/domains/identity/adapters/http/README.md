# Identity HTTP adapter

**Status:** CORE-01 development implementation authorized.

## Responsibility
Expose approved personal identity endpoints.

## What belongs here
handler.go, routes.go, request.go, response.go and tests.

## Design pattern
Thin net/http transport adapter.

## Boundary rules
No auth bypass, no leaking account existence or other people's data. Use shared response helpers and Validator v10; map typed errors without exposing causes. Propagate request context and log only sanitized stages with correlation IDs. Redirects and 204s remain protocol-native. Development routes only under the approved CORE-01 scope.

## Completion evidence
Contract/envelope, field validation, malformed input, unauthorized, dependency failure and session tests.

Reconcile against approved private requirements before declaring CORE-01 complete. Keep private requirements out of public Git; Build 00 production and release gates remain open.
