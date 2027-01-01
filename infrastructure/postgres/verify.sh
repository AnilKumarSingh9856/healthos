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
assert_denied control_app healthos_tenant 'SELECT 1;'
assert_denied tenant_app healthos_control 'SELECT 1;'
echo "Database connectivity, restricted roles and cross-plane access checks passed."

db_psql tenant_app healthos_tenant tenant_app --file=/ops/verify-rls.sql
echo "Synthetic RLS and transaction rollback checks completed."

assert_denied control_app healthos_control "UPDATE identity.users SET status = 'closed';"
assert_denied control_app healthos_control "UPDATE healthos.users SET public_id = 'usr-0000000000000000';"
db_psql control_app healthos_control control_app <<'SQL'
BEGIN;
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_namespace WHERE nspname = 'legacy_control'
               AND has_schema_privilege(current_user, oid, 'USAGE')) THEN
        RAISE EXCEPTION 'unexpected archive access';
    END IF;
    INSERT INTO healthos.users (id, public_id, status)
        VALUES ('01930000-0000-7000-8000-000000000001', 'usr-0123456789abcdef', 'active');
    IF NOT EXISTS (SELECT FROM identity.users WHERE public_id = 'usr-0123456789abcdef') THEN
        RAISE EXCEPTION 'legacy insert missing from identity schema';
    END IF;
    BEGIN
        INSERT INTO identity.users (id, public_id, status)
            VALUES ('01930000-0000-7000-8000-000000000002', 'usr-0123456789abcdef', 'active');
        RAISE EXCEPTION 'duplicate public ID accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO identity.users (id, public_id, status)
            VALUES ('01930000-0000-7000-8000-000000000003', 'invalid', 'pending');
        RAISE EXCEPTION 'invalid public ID accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END $$;
ROLLBACK;
SQL
assert_denied auth_app healthos_tenant 'SELECT 1'
assert_denied control_app healthos_control 'SELECT password_hash FROM auth.credentials'
assert_denied auth_app healthos_control 'SELECT id FROM identity.users'
assert_denied auth_app healthos_control 'UPDATE identity.users SET status = status'
assert_denied auth_app healthos_control 'BEGIN; DELETE FROM auth.credentials; ROLLBACK'
assert_denied auth_app healthos_control 'BEGIN; CREATE TABLE auth.probe(id integer); ROLLBACK'
db_psql auth_app healthos_control auth_app -c 'SELECT user_id,email_normalized,password_hash FROM auth.credentials LIMIT 0'
db_psql auth_app healthos_control auth_app -c 'SELECT credential_version FROM auth.credentials LIMIT 0'
assert_denied auth_app healthos_control "UPDATE auth.credentials SET email_normalized=email_normalized"
assert_denied auth_app healthos_control "UPDATE auth.credentials SET email_verified_at=now()"
db_psql auth_app healthos_control auth_app -c 'BEGIN; UPDATE auth.credentials SET password_hash=password_hash,credential_version=credential_version WHERE false; ROLLBACK'
db_psql auth_app healthos_control auth_app -c 'SELECT id,user_id,token_hash,created_at,expires_at,consumed_at FROM auth.password_recovery_challenges LIMIT 0'
assert_denied auth_app healthos_control 'UPDATE auth.password_recovery_challenges SET token_hash=token_hash'
db_psql auth_app healthos_control auth_app -c 'BEGIN; UPDATE auth.password_recovery_challenges SET consumed_at=consumed_at WHERE false; ROLLBACK'
db_psql auth_app healthos_control auth_app -c 'BEGIN; UPDATE auth.password_recovery_ip_buckets SET tokens=tokens WHERE false; ROLLBACK'
assert_denied auth_app healthos_control "UPDATE auth.password_recovery_ip_buckets SET endpoint=endpoint"
assert_denied auth_app healthos_control "UPDATE auth.password_recovery_ip_buckets SET peer_ip=peer_ip"
assert_denied auth_app postgres 'SELECT 1'
assert_denied auth_app healthos_control 'SELECT status FROM identity.users'
assert_denied auth_app healthos_control 'SELECT * FROM healthos.users'
assert_denied auth_app healthos_control 'BEGIN; DELETE FROM identity.users; ROLLBACK'
assert_denied auth_app healthos_control "BEGIN; UPDATE identity.users SET status='active'; ROLLBACK"
assert_denied auth_app healthos_control 'BEGIN; INSERT INTO identity.users(created_at) VALUES(now()); ROLLBACK'
assert_denied control_app healthos_control 'SELECT email_normalized FROM auth.credentials'
assert_denied control_app healthos_control 'BEGIN; INSERT INTO auth.credentials DEFAULT VALUES; ROLLBACK'
db_psql auth_app healthos_control auth_app <<'SQL'
DO $$
BEGIN
 IF EXISTS (SELECT FROM pg_roles WHERE rolname=current_user AND
   (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR rolinherit))
   OR has_database_privilege(current_user,current_database(),'TEMP')
   OR has_schema_privilege(current_user,'identity','CREATE')
   OR has_any_column_privilege(current_user,'identity.users','UPDATE,SELECT')
 THEN RAISE EXCEPTION 'unexpected Auth role privileges'; END IF;
END $$;
SQL
assert_denied control_app healthos_control 'SELECT token_hash FROM auth.email_registrations'
assert_denied control_app healthos_control 'SELECT token_hash FROM auth.password_recovery_challenges'
assert_denied auth_app healthos_control 'BEGIN; UPDATE auth.email_registrations SET expires_at=now(); ROLLBACK'
assert_denied auth_app healthos_control 'BEGIN; UPDATE auth.credentials SET email_verified_at=now(); ROLLBACK'
assert_denied auth_app healthos_control 'BEGIN; INSERT INTO auth.email_registrations(created_at) VALUES(now()); ROLLBACK'
