-- Move the existing relation with its keys, grants, indexes and triggers.
CREATE SCHEMA identity AUTHORIZATION control_migrator;
REVOKE ALL ON SCHEMA identity FROM PUBLIC;
GRANT USAGE ON SCHEMA identity TO control_app;
ALTER TABLE healthos.users SET SCHEMA identity;
ALTER FUNCTION healthos.prevent_user_identifier_change() SET SCHEMA identity;

-- Preserve legacy reads and inserts with the caller's permissions.
CREATE VIEW healthos.users WITH (security_invoker = true) AS
    SELECT id, public_id, status, created_at, updated_at FROM identity.users;
GRANT SELECT, INSERT ON healthos.users TO control_app;
