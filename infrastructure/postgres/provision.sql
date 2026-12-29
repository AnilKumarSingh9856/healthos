\set ON_ERROR_STOP on
\getenv auth_app_password AUTH_APP_PASSWORD
\getenv control_migrator_password CONTROL_MIGRATOR_PASSWORD
\getenv control_app_password CONTROL_APP_PASSWORD
\getenv tenant_migrator_password TENANT_MIGRATOR_PASSWORD
\getenv tenant_app_password TENANT_APP_PASSWORD
-- Single provisioning session; prevents concurrent bootstrap races.
SELECT pg_advisory_lock(728001);
SELECT format('CREATE ROLE %I LOGIN', name)
FROM (VALUES ('auth_app'), ('control_migrator'), ('control_app'), ('tenant_migrator'), ('tenant_app')) AS roles(name)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = roles.name)
\gexec
ALTER ROLE control_migrator LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD :'control_migrator_password';
ALTER ROLE control_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD :'control_app_password';
ALTER ROLE auth_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD :'auth_app_password';
ALTER ROLE tenant_migrator LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD :'tenant_migrator_password';
ALTER ROLE tenant_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD :'tenant_app_password';

SELECT 'CREATE DATABASE healthos_control OWNER control_migrator'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'healthos_control')
\gexec
SELECT 'CREATE DATABASE healthos_tenant OWNER tenant_migrator'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'healthos_tenant')
\gexec
-- Fail closed if an existing database is owned by an unexpected role.
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM pg_database
    WHERE (datname = 'healthos_control' AND pg_get_userbyid(datdba) <> 'control_migrator')
       OR (datname = 'healthos_tenant' AND pg_get_userbyid(datdba) <> 'tenant_migrator')
  ) THEN RAISE EXCEPTION 'Unexpected database owner'; END IF;
END $$;
REVOKE ALL ON DATABASE postgres, template1 FROM PUBLIC;
REVOKE ALL ON DATABASE healthos_control, healthos_tenant FROM PUBLIC;
REVOKE ALL ON DATABASE healthos_control FROM tenant_migrator, tenant_app;
REVOKE ALL ON DATABASE healthos_tenant FROM control_migrator, control_app;
REVOKE ALL ON DATABASE healthos_control FROM control_app;
REVOKE ALL ON DATABASE healthos_tenant FROM tenant_app;
REVOKE ALL ON DATABASE healthos_tenant, healthos_control FROM auth_app;
GRANT CONNECT ON DATABASE healthos_control TO auth_app;
GRANT CONNECT ON DATABASE healthos_control TO control_app;
GRANT CONNECT ON DATABASE healthos_tenant TO tenant_app;
SELECT pg_advisory_unlock(728001);
