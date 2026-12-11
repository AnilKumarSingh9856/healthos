-- Initial control-plane database metadata; no product records.
SELECT pg_advisory_xact_lock(728002);
REVOKE ALL ON SCHEMA public FROM PUBLIC;
CREATE SCHEMA IF NOT EXISTS healthos AUTHORIZATION control_migrator;
REVOKE ALL ON SCHEMA healthos FROM PUBLIC;
REVOKE ALL ON SCHEMA healthos FROM control_app;
GRANT USAGE ON SCHEMA healthos TO control_app;
CREATE TABLE IF NOT EXISTS healthos.schema_migrations (
    version bigint PRIMARY KEY,
    name text NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now()
);
REVOKE ALL ON healthos.schema_migrations FROM PUBLIC, control_app;
INSERT INTO healthos.schema_migrations(version, name)
VALUES (1, 'foundation') ON CONFLICT (version) DO NOTHING;
