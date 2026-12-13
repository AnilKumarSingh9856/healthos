#!/usr/bin/env bash
set -euo pipefail
source /ops/common.sh
KEYCLOAK_DB_PASSWORD=$(read_secret keycloak_db) || exit 1
export KEYCLOAK_DB_PASSWORD
db_psql postgres postgres db_admin --file=/idp/provision.sql
unset KEYCLOAK_DB_PASSWORD
# Authenticate as the owner; fail if secrets were lost or replaced.
actual=$(db_psql keycloak_app healthos_keycloak keycloak_db -qAt -c "SELECT (NOT rolsuper AND NOT rolcreatedb AND NOT rolcreaterole AND NOT rolreplication AND NOT rolbypassrls AND NOT has_database_privilege(current_user,'healthos_control','CONNECT') AND NOT has_database_privilege(current_user,'healthos_tenant','CONNECT') AND NOT has_database_privilege('control_app',current_database(),'CONNECT') AND NOT has_database_privilege('tenant_app',current_database(),'CONNECT') AND NOT has_database_privilege('control_migrator',current_database(),'CONNECT') AND NOT has_database_privilege('tenant_migrator',current_database(),'CONNECT'))::text FROM pg_roles WHERE rolname=current_user")
[[ "$actual" == true ]] || { echo "Keycloak database boundary check failed" >&2; exit 1; }
echo "Keycloak database ownership and plane separation verified."
