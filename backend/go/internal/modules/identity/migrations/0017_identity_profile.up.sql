ALTER TABLE identity.users
    ADD COLUMN display_name text,
    ADD COLUMN profile_version bigint NOT NULL DEFAULT 1;

ALTER TABLE identity.users
    ADD CONSTRAINT users_display_name_length
        CHECK (
            display_name IS NULL OR (
                char_length(display_name) BETWEEN 1 AND 100
                AND octet_length(display_name) <= 400
                AND display_name = btrim(display_name)
            )
        ) NOT VALID,
    ADD CONSTRAINT users_profile_version_positive
        CHECK (profile_version > 0) NOT VALID;

ALTER TABLE identity.users
    VALIDATE CONSTRAINT users_display_name_length,
    VALIDATE CONSTRAINT users_profile_version_positive;

REVOKE ALL PRIVILEGES ON TABLE identity.users FROM control_app;

GRANT SELECT (id, public_id, status, display_name, profile_version, created_at, updated_at)
    ON identity.users TO control_app;
GRANT INSERT (id, public_id, status, created_at, updated_at)
    ON identity.users TO control_app;
GRANT UPDATE (display_name, profile_version, updated_at)
    ON identity.users TO control_app;
