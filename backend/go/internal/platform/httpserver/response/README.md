# HTTP response mapping

**Status:** Implemented — common JSON response helpers

## Responsibility
Consistent JSON success/error envelopes, status mapping, field-level validation errors and pagination.

## What belongs here
Success (`success`, `message`, `data`) and error (`success`, `message`, `error_code`, optional `errors`) response types, helpers and focused tests.

## Design pattern
Map `shared/apperror` codes to safe HTTP responses. The API envelope is the documented contract; do not mix it with RFC problem details.

## Boundary rules
Do not expose SQL/provider errors, credentials, tokens, patient data, stack traces or submitted values. Use standard `http.Redirect` and direct protocol-specific writers for redirects, streaming/downloads, HEAD and no-content statuses.

## Completion evidence
Status, envelope, content-type, redaction, HEAD/204 and OpenAPI contract tests.

All JSON API handlers use these helpers rather than constructing response JSON themselves. Keep OpenAPI schemas and stable error codes synchronized with the implementation.
