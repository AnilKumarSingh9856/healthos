-- Versions 2 through 10 are retired. Keep previous development records
-- private to the migrator and carry forward only the account fields.
DO $$
BEGIN
    IF EXISTS (SELECT FROM healthos.schema_migrations WHERE version BETWEEN 2 AND 10) THEN
        IF to_regclass('healthos.users') IS NOT NULL THEN
            LOCK TABLE healthos.users IN ACCESS EXCLUSIVE MODE;
        END IF;
        ALTER SCHEMA healthos RENAME TO legacy_control;
        REVOKE ALL ON SCHEMA legacy_control FROM PUBLIC, control_app;
        REVOKE ALL ON ALL TABLES IN SCHEMA legacy_control FROM PUBLIC, control_app;
        REVOKE ALL ON ALL FUNCTIONS IN SCHEMA legacy_control FROM PUBLIC, control_app;
        CREATE SCHEMA healthos AUTHORIZATION control_migrator;
        REVOKE ALL ON SCHEMA healthos FROM PUBLIC;
        GRANT USAGE ON SCHEMA healthos TO control_app;
        ALTER TABLE legacy_control.schema_migrations SET SCHEMA healthos;
    END IF;
END $$;

CREATE TABLE healthos.users (
    id uuid PRIMARY KEY,
    public_id varchar(32) UNIQUE CHECK (public_id ~ '^usr-[0123456789abcdefghjkmnpqrstvwxyz]{16}$'),
    status text NOT NULL CHECK (status IN ('pending', 'active', 'suspended', 'closed')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

DO $$
BEGIN
    IF to_regclass('legacy_control.users') IS NOT NULL THEN
        IF EXISTS (SELECT FROM healthos.schema_migrations WHERE version = 5) THEN
            INSERT INTO healthos.users SELECT id, public_id, status, created_at, updated_at FROM legacy_control.users;
        ELSE
            INSERT INTO healthos.users SELECT id, NULL, status, created_at, updated_at FROM legacy_control.users;
        END IF;
    END IF;
END $$;

-- Only databases stopped at version 4 have users without public IDs.
-- PostgreSQL 17 gen_random_uuid() is backed by the system CSPRNG. Two independent
-- UUIDs provide ten unconstrained bytes, then the migration encodes those 80 bits.
DO $$
DECLARE
    user_row record;
    entropy bytea;
    alphabet text := '0123456789abcdefghjkmnpqrstvwxyz';
    suffix text;
    bit_offset integer;
    byte_offset integer;
    value integer;
    digit integer;
    attempt integer;
BEGIN
    FOR user_row IN SELECT id FROM healthos.users WHERE public_id IS NULL LOOP
        FOR attempt IN 1..5 LOOP
            entropy := substring(uuid_send(gen_random_uuid()) FROM 1 FOR 6)
                       || substring(uuid_send(gen_random_uuid()) FROM 13 FOR 4)
                       || decode('00', 'hex');
            suffix := '';
            FOR digit IN 0..15 LOOP
                bit_offset := digit * 5;
                byte_offset := bit_offset / 8;
                value := (get_byte(entropy, byte_offset) << 8)
                         | COALESCE(get_byte(entropy, byte_offset + 1), 0);
                value := (value >> (11 - (bit_offset % 8))) & 31;
                suffix := suffix || substr(alphabet, value + 1, 1);
            END LOOP;
            IF NOT EXISTS (SELECT 1 FROM healthos.users WHERE public_id = 'usr-' || suffix AND id <> user_row.id) THEN
                UPDATE healthos.users SET public_id = 'usr-' || suffix WHERE id = user_row.id;
                EXIT;
            END IF;
            IF attempt = 5 THEN
                RAISE EXCEPTION 'unable to backfill unique public user identifier after bounded retries';
            END IF;
        END LOOP;
    END LOOP;
END $$;
ALTER TABLE healthos.users ALTER COLUMN public_id SET NOT NULL;

CREATE FUNCTION healthos.prevent_user_identifier_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id OR NEW.public_id IS DISTINCT FROM OLD.public_id THEN
        RAISE EXCEPTION 'user identifiers are immutable';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER users_identifiers_immutable BEFORE UPDATE ON healthos.users
    FOR EACH ROW EXECUTE FUNCTION healthos.prevent_user_identifier_change();

GRANT SELECT, INSERT ON healthos.users TO control_app;
