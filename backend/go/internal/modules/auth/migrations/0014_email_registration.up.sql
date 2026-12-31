-- Historical credentials remain unverified. No implicit account association.
ALTER TABLE auth.credentials ADD COLUMN email_verified_at timestamptz;
GRANT SELECT (email_verified_at), INSERT (email_verified_at) ON auth.credentials TO auth_app;

-- Each delivery reservation counts in the sliding window, including failures.
CREATE TABLE auth.email_registrations (
    id uuid PRIMARY KEY,
    email_normalized varchar(254) COLLATE "C" NOT NULL
        CHECK (email_normalized ~ '^[!-~]+$' AND email_normalized = lower(email_normalized)
               AND email_normalized ~ '^[^@]+@[^@]+$'),
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at)
);
CREATE INDEX email_registrations_recent ON auth.email_registrations(email_normalized,created_at DESC);
CREATE INDEX email_registrations_cleanup ON auth.email_registrations(created_at);
GRANT SELECT, DELETE, INSERT (id,email_normalized,token_hash,expires_at)
    ON auth.email_registrations TO auth_app;
