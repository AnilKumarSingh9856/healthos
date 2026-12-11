#!/usr/bin/env bash
set -euo pipefail
source /ops/common.sh
# Explicit bootstrap migrations only. General migration engine remains an ADR.
db_psql control_migrator healthos_control control_migrator --single-transaction --file=/migrations/control/0001_foundation.up.sql
db_psql tenant_migrator healthos_tenant tenant_migrator --single-transaction --file=/migrations/tenant/0001_foundation.up.sql
echo "Foundation migrations applied."
