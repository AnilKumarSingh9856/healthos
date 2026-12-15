-- CORE-01 additive identity model and public identifier standardization.
-- Existing UUID primary keys, identity values, and profile email columns remain intact.

ALTER TABLE healthos.users
    ADD COLUMN public_id varchar(32),
    ADD COLUMN status_changed_at timestamptz,
    ADD COLUMN last_login_at timestamptz,
    ADD COLUMN closed_at timestamptz,
    ADD COLUMN version bigint NOT NULL DEFAULT 1;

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

UPDATE healthos.users
SET status_changed_at = now(),
    closed_at = CASE WHEN status = 'closed' THEN updated_at ELSE NULL END,
    last_login_at = (
        SELECT max(s.created_at)
        FROM healthos.application_sessions s
        WHERE s.user_id = healthos.users.id
    );

ALTER TABLE healthos.users
    ALTER COLUMN public_id SET NOT NULL,
    ALTER COLUMN status_changed_at SET DEFAULT now(),
    ALTER COLUMN status_changed_at SET NOT NULL,
    ADD CONSTRAINT users_public_id_unique UNIQUE (public_id),
    ADD CONSTRAINT users_public_id_format CHECK (public_id ~ '^usr-[0123456789abcdefghjkmnpqrstvwxyz]{16}$'),
    DROP CONSTRAINT users_status_check,
    ADD CONSTRAINT users_status_check CHECK (status IN ('pending', 'active', 'suspended', 'closed')),
    ADD CONSTRAINT users_closed_at_check CHECK ((status = 'closed') = (closed_at IS NOT NULL));
COMMENT ON COLUMN healthos.users.status_changed_at IS 'Timestamp at which HealthOS adopted the current status; migrated rows use the migration baseline.';

CREATE FUNCTION healthos.prevent_user_identifier_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id OR NEW.public_id IS DISTINCT FROM OLD.public_id THEN
        RAISE EXCEPTION 'user identifiers are immutable' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER users_identifiers_immutable
    BEFORE UPDATE ON healthos.users
    FOR EACH ROW EXECUTE FUNCTION healthos.prevent_user_identifier_change();
REVOKE ALL ON FUNCTION healthos.prevent_user_identifier_change() FROM PUBLIC;

CREATE FUNCTION healthos.enforce_account_status_transition() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status IS DISTINCT FROM OLD.status THEN
        IF OLD.status = 'closed'
           OR NOT ((OLD.status = 'pending' AND NEW.status IN ('active', 'suspended', 'closed'))
                OR (OLD.status = 'active' AND NEW.status IN ('suspended', 'closed'))
                OR (OLD.status = 'suspended' AND NEW.status IN ('active', 'closed'))) THEN
            RAISE EXCEPTION 'invalid account status transition' USING ERRCODE = '23514';
        END IF;
        IF NEW.version <> OLD.version + 1 OR NEW.status_changed_at <= OLD.status_changed_at THEN
            RAISE EXCEPTION 'account status transition requires a new version and timestamp' USING ERRCODE = '23514';
        END IF;
    ELSIF NEW.status_changed_at IS DISTINCT FROM OLD.status_changed_at OR NEW.closed_at IS DISTINCT FROM OLD.closed_at THEN
        RAISE EXCEPTION 'account lifecycle timestamps change only with status' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER users_status_transition_guard
    BEFORE UPDATE ON healthos.users
    FOR EACH ROW EXECUTE FUNCTION healthos.enforce_account_status_transition();
REVOKE ALL ON FUNCTION healthos.enforce_account_status_transition() FROM PUBLIC;

ALTER TABLE healthos.user_profiles
    ADD COLUMN middle_name text,
    ADD COLUMN preferred_name text,
    ADD COLUMN locale text NOT NULL DEFAULT 'en',
    ADD COLUMN timezone text NOT NULL DEFAULT 'UTC',
    ADD COLUMN created_at timestamptz,
    ADD COLUMN version bigint NOT NULL DEFAULT 1,
    ADD CONSTRAINT user_profiles_middle_name_length CHECK (middle_name IS NULL OR char_length(middle_name) <= 100),
    ADD CONSTRAINT user_profiles_preferred_name_length CHECK (preferred_name IS NULL OR char_length(preferred_name) <= 100),
    ADD CONSTRAINT user_profiles_given_name_length CHECK (char_length(given_name) <= 100),
    ADD CONSTRAINT user_profiles_family_name_length CHECK (char_length(family_name) <= 100),
    ADD CONSTRAINT user_profiles_display_name_length CHECK (char_length(display_name) <= 200);
UPDATE healthos.user_profiles p
SET created_at = u.created_at
FROM healthos.users u WHERE u.id = p.user_id;
ALTER TABLE healthos.user_profiles ALTER COLUMN created_at SET NOT NULL;

CREATE FUNCTION healthos.enforce_profile_version() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.user_id IS DISTINCT FROM OLD.user_id OR NEW.created_at IS DISTINCT FROM OLD.created_at
       OR NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'profile updates require immutable ownership and an incremented version' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER user_profiles_version_guard
    BEFORE UPDATE ON healthos.user_profiles
    FOR EACH ROW EXECUTE FUNCTION healthos.enforce_profile_version();
REVOKE ALL ON FUNCTION healthos.enforce_profile_version() FROM PUBLIC;

ALTER TABLE healthos.user_identities
    ADD COLUMN status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    ADD COLUMN linked_at timestamptz,
    ADD COLUMN last_used_at timestamptz,
    ADD COLUMN revoked_at timestamptz;
UPDATE healthos.user_identities i
SET linked_at = i.created_at,
    last_used_at = (
        SELECT max(s.created_at) FROM healthos.application_sessions s
        WHERE s.user_id = i.user_id
    )
WHERE (SELECT count(*) FROM healthos.user_identities same_user WHERE same_user.user_id=i.user_id) = 1;
-- Every mapping has a known creation timestamp, even when legacy sessions cannot
-- be attributed to one of several mappings.
UPDATE healthos.user_identities SET linked_at = created_at WHERE linked_at IS NULL;
ALTER TABLE healthos.user_identities ALTER COLUMN linked_at SET NOT NULL;
ALTER TABLE healthos.user_identities
    ADD CONSTRAINT user_identities_revocation_check CHECK ((status = 'revoked') = (revoked_at IS NOT NULL)),
    ADD CONSTRAINT user_identities_id_user_unique UNIQUE (id, user_id);

CREATE FUNCTION healthos.prevent_identity_mapping_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id OR NEW.user_id IS DISTINCT FROM OLD.user_id
       OR NEW.issuer IS DISTINCT FROM OLD.issuer OR NEW.subject IS DISTINCT FROM OLD.subject THEN
        RAISE EXCEPTION 'identity mapping is immutable' USING ERRCODE = '23514';
    END IF;
    IF OLD.status = 'revoked' AND NEW.status <> 'revoked' THEN
        RAISE EXCEPTION 'revoked identity mapping cannot be reactivated' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER user_identity_mapping_immutable
    BEFORE UPDATE ON healthos.user_identities
    FOR EACH ROW EXECUTE FUNCTION healthos.prevent_identity_mapping_change();
REVOKE ALL ON FUNCTION healthos.prevent_identity_mapping_change() FROM PUBLIC;

CREATE TABLE healthos.user_contacts (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES healthos.users(id) ON DELETE RESTRICT,
    type text NOT NULL CHECK (type IN ('email', 'phone')),
    value text NOT NULL CHECK (char_length(value) BETWEEN 1 AND 320),
    normalized_value text NOT NULL CHECK (char_length(normalized_value) BETWEEN 1 AND 320),
    label text CHECK (label IS NULL OR char_length(label) <= 80),
    is_primary boolean NOT NULL DEFAULT false,
    verified_at timestamptz,
    verified_identity_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    CONSTRAINT user_contacts_verification_pair CHECK ((verified_at IS NULL) = (verified_identity_id IS NULL)),
    CONSTRAINT user_contacts_identity_owner_fk
        FOREIGN KEY (verified_identity_id, user_id)
        REFERENCES healthos.user_identities(id, user_id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX user_contacts_active_value_unique
    ON healthos.user_contacts(user_id, type, normalized_value) WHERE revoked_at IS NULL;
CREATE UNIQUE INDEX user_contacts_active_primary_unique
    ON healthos.user_contacts(user_id, type) WHERE revoked_at IS NULL AND is_primary;
CREATE INDEX user_contacts_user_type_idx ON healthos.user_contacts(user_id, type) WHERE revoked_at IS NULL;

CREATE FUNCTION healthos.invalidate_contact_verification_on_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.type IS DISTINCT FROM OLD.type OR NEW.normalized_value IS DISTINCT FROM OLD.normalized_value THEN
        NEW.verified_at := NULL;
        NEW.verified_identity_id := NULL;
    END IF;
    NEW.updated_at := now();
    RETURN NEW;
END $$;
CREATE TRIGGER user_contacts_value_change_invalidates_verification
    BEFORE UPDATE ON healthos.user_contacts
    FOR EACH ROW EXECUTE FUNCTION healthos.invalidate_contact_verification_on_change();
REVOKE ALL ON FUNCTION healthos.invalidate_contact_verification_on_change() FROM PUBLIC;

-- Preserve verified emails as contacts. The old schema has no verification timestamp,
-- so verified_at records the import observation time rather than an invented history.
WITH verified AS (
    SELECT i.user_id, i.email,
        split_part(i.email, '@', 1) || '@' || lower(split_part(i.email, '@', 2)) AS normalized,
        i.id AS identity_id, i.created_at
    FROM healthos.user_identities i
    WHERE i.email_verified AND i.email <> '' AND position('@' IN i.email) > 1
      AND position('@' IN split_part(i.email, '@', 2)) = 0
    UNION ALL
    SELECT p.user_id, p.email,
        split_part(p.email, '@', 1) || '@' || lower(split_part(p.email, '@', 2)),
        NULL::uuid, p.updated_at
    FROM healthos.user_profiles p
    WHERE p.email <> '' AND position('@' IN p.email) > 1
      AND position('@' IN split_part(p.email, '@', 2)) = 0
), ranked AS (
    SELECT *, row_number() OVER (PARTITION BY user_id, normalized ORDER BY (identity_id IS NOT NULL) DESC, created_at, identity_id) AS duplicate_rank
    FROM verified
), unique_contacts AS (
    SELECT *, row_number() OVER (PARTITION BY user_id ORDER BY (identity_id IS NOT NULL) DESC, created_at, normalized) AS primary_rank
    FROM ranked WHERE duplicate_rank = 1
)
INSERT INTO healthos.user_contacts(
    id, user_id, type, value, normalized_value, is_primary,
    verified_at, verified_identity_id, created_at, updated_at
)
SELECT gen_random_uuid(), user_id, 'email', email, normalized, primary_rank = 1,
       CASE WHEN identity_id IS NULL THEN NULL ELSE now() END, identity_id, now(), now()
FROM unique_contacts;

ALTER TABLE healthos.application_sessions
    ADD COLUMN user_identity_id uuid,
    ADD COLUMN revocation_reason text,
    ADD COLUMN ip_address_inet inet;

UPDATE healthos.application_sessions
SET ip_address_inet = ip_address::inet
WHERE ip_address <> '' AND pg_input_is_valid(ip_address, 'inet');

-- Link only users with exactly one known provider mapping. Ambiguous legacy sessions
-- cannot be safely attributed and are revoked, forcing reauthentication.
WITH unique_identity AS (
    SELECT user_id, (array_agg(id ORDER BY id))[1] AS identity_id
    FROM healthos.user_identities GROUP BY user_id HAVING count(*) = 1
)
UPDATE healthos.application_sessions s
SET user_identity_id = i.identity_id
FROM unique_identity i WHERE s.user_id = i.user_id;

UPDATE healthos.application_sessions
SET revoked_at = COALESCE(revoked_at, now()),
    revocation_reason = 'identity_mapping_unavailable'
WHERE user_identity_id IS NULL;

ALTER TABLE healthos.application_sessions
    ADD CONSTRAINT application_sessions_user_identity_fk
        FOREIGN KEY (user_identity_id, user_id)
        REFERENCES healthos.user_identities(id, user_id) ON DELETE RESTRICT,
    ADD CONSTRAINT application_sessions_revocation_reason_check
        CHECK (revocation_reason IS NULL OR (revoked_at IS NOT NULL AND char_length(revocation_reason) <= 120)),
    ADD CONSTRAINT application_sessions_identity_required_check
        CHECK (user_identity_id IS NOT NULL OR revoked_at IS NOT NULL);
CREATE INDEX application_sessions_identity_active_idx
    ON healthos.application_sessions(user_identity_id, expires_at)
    WHERE revoked_at IS NULL;

GRANT SELECT, INSERT ON healthos.users TO control_app;
GRANT UPDATE (status, status_changed_at, last_login_at, closed_at, updated_at, version) ON healthos.users TO control_app;
GRANT SELECT, INSERT ON healthos.user_identities TO control_app;
GRANT UPDATE (email, email_verified, updated_at, last_used_at, status, revoked_at) ON healthos.user_identities TO control_app;
GRANT SELECT, INSERT ON healthos.user_profiles TO control_app;
GRANT UPDATE (display_name, given_name, family_name, middle_name, preferred_name, locale, timezone, email, updated_at, version) ON healthos.user_profiles TO control_app;
GRANT SELECT, INSERT ON healthos.user_contacts TO control_app;
GRANT SELECT, INSERT ON healthos.application_sessions TO control_app;
GRANT UPDATE (last_seen_at, revoked_at, revocation_reason) ON healthos.application_sessions TO control_app;
REVOKE ALL ON healthos.user_contacts FROM PUBLIC;
