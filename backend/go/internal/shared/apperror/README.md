# Application errors

**Status:** Implemented — reusable application errors

## Responsibility
Stable semantic error categories independent of HTTP and SQL.

## What belongs here
Stable error codes, safe public messages, typed wrapping and classification. Preserve underlying causes for `errors.Is`/`errors.As` without exposing them in API responses.

## Design pattern
Typed errors and errors.Is/As.

## Boundary rules
Never carry secrets or raw clinical data; map transport status in response adapter.

## Completion evidence
Tests cover matching, wrapping, typed access, safe messages and adapter/status mapping in the platform response package.

Do not add transport status codes, SQL-specific errors or unreviewed catch-all codes here. Translate dependency errors at adapter boundaries and map stable codes to HTTP in `platform/httpserver/response`.
