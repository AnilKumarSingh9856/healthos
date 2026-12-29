CREATE SCHEMA auth AUTHORIZATION control_migrator;
REVOKE ALL ON SCHEMA auth FROM PUBLIC;
GRANT USAGE ON SCHEMA auth TO auth_app;
CREATE TABLE auth.credentials (
    user_id uuid PRIMARY KEY REFERENCES identity.users(id) ON DELETE RESTRICT,
    email_normalized varchar(254) COLLATE "C" NOT NULL UNIQUE
        CHECK (email_normalized ~ '^[!-~]+$' AND email_normalized = lower(email_normalized)
               AND email_normalized ~ '^[^@]+@[^@]+$'),
    password_hash text NOT NULL CHECK (password_hash LIKE '$argon2id$v=19$%' AND length(password_hash) <= 256),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
GRANT SELECT (user_id, email_normalized, password_hash),
      INSERT (user_id, email_normalized, password_hash) ON auth.credentials TO auth_app;
GRANT USAGE ON SCHEMA identity TO auth_app;
GRANT INSERT (id, public_id, status) ON identity.users TO auth_app;
