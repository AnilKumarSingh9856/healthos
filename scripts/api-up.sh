#!/usr/bin/env bash
# Development API startup: the provider-generated client ID is required.
set -euo pipefail
cd "$(dirname "$0")/.."
file=.secrets/zitadel-client-id
if [[ ! -f "$file" || -L "$file" ]]; then
  echo "Missing verified development OIDC client ID; run make idp-up." >&2
  exit 1
fi
client_id=$(cat "$file")
if [[ ! "$client_id" =~ ^[A-Za-z0-9@._-]{1,200}$ ]]; then
  echo "Invalid development OIDC client ID; run make idp-up." >&2
  exit 1
fi
export HEALTHOS_OIDC_CLIENT_ID="$client_id"
export HEALTHOS_UID=$(id -u) HEALTHOS_GID=$(id -g)
if ! docker compose up -d --build --wait --wait-timeout 120 api; then
  docker compose ps -a api >&2 || true
  # Report only the application's known sanitized startup messages, not raw logs.
  docker compose logs --no-color --tail 100 api 2>&1 | python3 -c '
import json, sys
allowed = {"configuration invalid", "logger configuration invalid", "API documentation unavailable", "control database configuration failed", "tenant database configuration failed", "OIDC configuration failed", "identity HTTP configuration failed", "api starting", "api failed"}
for line in sys.stdin:
    raw = line.partition("|")[2].strip()
    if raw in allowed:
        print(raw)
        continue
    try:
        event = json.loads(raw)
    except ValueError:
        continue
    message = event.get("message")
    if isinstance(message, str) and message in allowed:
        print(message)
' >&2 || true
  exit 1
fi
