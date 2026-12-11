#!/usr/bin/env bash
set -euo pipefail
read_secret() {
  local value
  value=$(cat "/run/secrets/$1")
  [[ "$value" =~ ^[0-9a-f]{64}$ ]] || { echo "Invalid secret: $1" >&2; return 1; }
  printf '%s' "$value"
}
db_psql() {
  local role=$1 database=$2 secret=$3
  shift 3
  local password
  password=$(read_secret "$secret") || return 1
  PGPASSWORD="$password" psql -X --no-password --set=ON_ERROR_STOP=1 --username="$role" --dbname="$database" "$@"
}
