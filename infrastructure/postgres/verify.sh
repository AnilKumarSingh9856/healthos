#!/usr/bin/env bash
set -euo pipefail
source /ops/common.sh
assert_denied() {
  local role=$1 database=$2 sql=$3 output
  if output=$(db_psql "$role" "$database" "$role" -qAt -c "$sql" 2>&1); then
    echo "Unexpected permission: $role on $database" >&2
    exit 1
  fi
  # A network/credential/syntax failure must not pass a permissions test.
  if [[ "$output" != *"permission denied"* ]]; then
    echo "Unexpected failure instead of permission denial: $role on $database" >&2
    exit 1
  fi
}
for plane in control tenant; do
  role="${plane}_app"
  database="healthos_${plane}"
  expected="$database:$role:true"
  actual=$(db_psql "$role" "$database" "$role" -qAt -c "SELECT current_database() || ':' || current_user || ':' || (NOT rolsuper AND NOT rolcreatedb AND NOT rolcreaterole AND NOT rolreplication AND NOT rolbypassrls AND NOT rolinherit AND has_schema_privilege(current_user, 'healthos', 'USAGE') AND NOT has_schema_privilege(current_user, 'healthos', 'CREATE') AND NOT has_database_privilege(current_user, current_database(), 'TEMP'))::text FROM pg_roles WHERE rolname=current_user")
  [[ "$actual" == "$expected" ]] || { echo "Role assertion failed: $role" >&2; exit 1; }
  assert_denied "$role" "$database" 'BEGIN; CREATE TABLE healthos.unauthorized_probe(id integer); ROLLBACK;'
  assert_denied "$role" "$database" 'SELECT * FROM healthos.schema_migrations;'
  assert_denied "$role" "$database" "BEGIN; INSERT INTO healthos.schema_migrations(version,name) VALUES (99999,'probe'); ROLLBACK;"
  assert_denied "$role" postgres 'SELECT 1;'
done
identity_privileges=$(db_psql control_app healthos_control control_app -qAt -c "SELECT (has_table_privilege(current_user,'healthos.users','SELECT') AND has_table_privilege(current_user,'healthos.users','INSERT') AND has_column_privilege(current_user,'healthos.users','status','UPDATE') AND NOT has_column_privilege(current_user,'healthos.users','id','UPDATE') AND NOT has_column_privilege(current_user,'healthos.users','public_id','UPDATE') AND has_table_privilege(current_user,'healthos.user_identities','SELECT') AND has_column_privilege(current_user,'healthos.user_identities','email','UPDATE') AND has_column_privilege(current_user,'healthos.user_identities','status','UPDATE') AND NOT has_column_privilege(current_user,'healthos.user_identities','user_id','UPDATE') AND NOT has_column_privilege(current_user,'healthos.user_identities','issuer','UPDATE') AND NOT has_column_privilege(current_user,'healthos.user_identities','subject','UPDATE') AND has_column_privilege(current_user,'healthos.user_profiles','display_name','UPDATE') AND has_column_privilege(current_user,'healthos.user_profiles','middle_name','UPDATE') AND has_column_privilege(current_user,'healthos.user_profiles','version','UPDATE') AND NOT has_column_privilege(current_user,'healthos.user_profiles','user_id','UPDATE') AND has_table_privilege(current_user,'healthos.user_contacts','SELECT') AND has_table_privilege(current_user,'healthos.user_contacts','INSERT') AND NOT has_table_privilege(current_user,'healthos.user_contacts','UPDATE') AND NOT has_table_privilege(current_user,'healthos.user_contacts','DELETE') AND has_column_privilege(current_user,'healthos.application_sessions','revoked_at','UPDATE') AND NOT has_column_privilege(current_user,'healthos.application_sessions','user_id','UPDATE') AND NOT has_column_privilege(current_user,'healthos.application_sessions','user_identity_id','UPDATE') AND has_table_privilege(current_user,'healthos.oidc_login_transactions','DELETE'))::text")
[[ "$identity_privileges" == true ]] || { echo "Identity runtime privileges are missing or too broad" >&2; exit 1; }
assert_denied control_app healthos_tenant 'SELECT 1;'
assert_denied tenant_app healthos_control 'SELECT 1;'
echo "Database connectivity, restricted roles and cross-plane access checks passed."

db_psql tenant_app healthos_tenant tenant_app --file=/ops/verify-rls.sql
echo "Synthetic RLS and transaction rollback checks completed."
