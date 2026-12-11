#!/usr/bin/env bash
set -euo pipefail
source /ops/common.sh
if [[ ${1:-} == --verify ]]; then
  for plane in control tenant; do
    role="${plane}_migrator"
    actual=$(db_psql "$role" "healthos_$plane" "$role" -qAt -c "SELECT count(*) FROM healthos.schema_migrations WHERE version=1 AND name='foundation'")
    [[ "$actual" == 1 ]] || { echo "Missing baseline migration: $plane" >&2; exit 1; }
  done
  echo "Both baseline migration records exist."
  exit 0
fi
[[ $# == 0 ]] || { echo "Unknown migration option" >&2; exit 2; }
# Explicit bootstrap migrations only. General migration engine remains an ADR.
db_psql control_migrator healthos_control control_migrator --single-transaction --file=/migrations/control/0001_foundation.up.sql
db_psql tenant_migrator healthos_tenant tenant_migrator --single-transaction --file=/migrations/tenant/0001_foundation.up.sql
echo "Foundation migrations applied."
