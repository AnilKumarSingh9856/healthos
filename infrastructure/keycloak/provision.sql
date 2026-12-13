\set ON_ERROR_STOP on
\getenv keycloak_db_password KEYCLOAK_DB_PASSWORD
SELECT pg_advisory_lock(728001);
-- Only create credentials once. Never rotate existing passwords implicitly.
SELECT format('CREATE ROLE keycloak_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD %L', :'keycloak_db_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='keycloak_app')
\gexec
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='keycloak_app' AND
    (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR NOT rolcanlogin))
  OR EXISTS (SELECT 1 FROM pg_auth_members WHERE member=(SELECT oid FROM pg_roles WHERE rolname='keycloak_app')) THEN
    RAISE EXCEPTION 'Unexpected Keycloak role privileges';
  END IF;
END $$;
SELECT 'CREATE DATABASE healthos_keycloak OWNER keycloak_app'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname='healthos_keycloak')
\gexec
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_database WHERE datname='healthos_keycloak' AND pg_get_userbyid(datdba)<>'keycloak_app') THEN
    RAISE EXCEPTION 'Unexpected Keycloak database owner';
  END IF;
END $$;
REVOKE ALL ON DATABASE healthos_keycloak FROM PUBLIC, control_app, tenant_app, control_migrator, tenant_migrator;
REVOKE ALL ON DATABASE healthos_control, healthos_tenant FROM keycloak_app;
SELECT pg_advisory_unlock(728001);
