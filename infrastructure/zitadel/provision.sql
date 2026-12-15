\set ON_ERROR_STOP on
\getenv zitadel_db_password ZITADEL_DB_PASSWORD
SELECT pg_advisory_lock(728002);
SELECT format('CREATE ROLE zitadel_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD %L', :'zitadel_db_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='zitadel_app')
\gexec
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='zitadel_app' AND (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR NOT rolcanlogin)) OR EXISTS (SELECT 1 FROM pg_auth_members WHERE member=(SELECT oid FROM pg_roles WHERE rolname='zitadel_app')) THEN RAISE EXCEPTION 'Unexpected ZITADEL role privileges'; END IF;
END $$;
SELECT 'CREATE DATABASE healthos_zitadel OWNER zitadel_app' WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname='healthos_zitadel')
\gexec
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_database WHERE datname='healthos_zitadel' AND pg_get_userbyid(datdba)<>'zitadel_app') THEN RAISE EXCEPTION 'Unexpected ZITADEL database owner'; END IF;
END $$;
REVOKE ALL ON DATABASE healthos_zitadel FROM PUBLIC, control_app, tenant_app, control_migrator, tenant_migrator;
REVOKE ALL ON DATABASE healthos_control, healthos_tenant FROM zitadel_app;
SELECT pg_advisory_unlock(728002);
