#!/usr/bin/env bash
set -euo pipefail
source /ops/common.sh
CONTROL_MIGRATOR_PASSWORD=$(read_secret control_migrator) || exit 1
export CONTROL_MIGRATOR_PASSWORD
AUTH_APP_PASSWORD=$(read_secret auth_app) || exit 1
export AUTH_APP_PASSWORD
CONTROL_APP_PASSWORD=$(read_secret control_app) || exit 1
export CONTROL_APP_PASSWORD
TENANT_MIGRATOR_PASSWORD=$(read_secret tenant_migrator) || exit 1
export TENANT_MIGRATOR_PASSWORD
TENANT_APP_PASSWORD=$(read_secret tenant_app) || exit 1
export TENANT_APP_PASSWORD
db_psql postgres postgres db_admin --file=/ops/provision.sql
unset AUTH_APP_PASSWORD CONTROL_MIGRATOR_PASSWORD CONTROL_APP_PASSWORD TENANT_MIGRATOR_PASSWORD TENANT_APP_PASSWORD
echo "Database roles and databases provisioned."
