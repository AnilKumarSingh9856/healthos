#!/usr/bin/env bash
set -euo pipefail
[[ $(id -u) != 0 ]] || { echo "Refusing root Keycloak process" >&2; exit 1; }
read_secret() {
  local value
  value=$(cat "/run/secrets/$1") || return 1
  [[ "$value" =~ ^[a-f0-9]{64}$ ]] || return 1
  printf '%s' "$value"
}
KC_DB_PASSWORD=$(read_secret keycloak_db) || { echo "Invalid database secret" >&2; exit 1; }
KC_BOOTSTRAP_ADMIN_PASSWORD=$(read_secret keycloak_admin) || { echo "Invalid bootstrap secret" >&2; exit 1; }
export KC_DB_PASSWORD KC_BOOTSTRAP_ADMIN_PASSWORD
# Development mode only. Never print passwords or pass them as arguments.
exec /opt/keycloak/bin/kc.sh start-dev --import-realm
