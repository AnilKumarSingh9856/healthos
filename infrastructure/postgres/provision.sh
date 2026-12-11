#!/usr/bin/env bash
set -euo pipefail
source /ops/common.sh
export CONTROL_MIGRATOR_PASSWORD=$(read_secret control_migrator)
export CONTROL_APP_PASSWORD=$(read_secret control_app)
export TENANT_MIGRATOR_PASSWORD=$(read_secret tenant_migrator)
export TENANT_APP_PASSWORD=$(read_secret tenant_app)
db_psql postgres postgres db_admin --file=/ops/provision.sql
unset CONTROL_MIGRATOR_PASSWORD CONTROL_APP_PASSWORD TENANT_MIGRATOR_PASSWORD TENANT_APP_PASSWORD
echo "Database roles and databases provisioned."
