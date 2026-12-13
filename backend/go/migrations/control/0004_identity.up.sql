-- CORE-01 universal identity and server-side sessions. No credentials or tokens.
CREATE TABLE healthos.users (
    id uuid PRIMARY KEY,
    status text NOT NULL CHECK (status IN ('active', 'suspended', 'closed')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE healthos.user_identities (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES healthos.users(id) ON DELETE RESTRICT,
    issuer text NOT NULL CHECK (issuer <> '' AND length(issuer) <= 2048),
    subject text NOT NULL CHECK (subject <> '' AND length(subject) <= 512),
    email text NOT NULL DEFAULT '',
    email_verified boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT user_identities_issuer_subject_unique UNIQUE (issuer, subject),
    CONSTRAINT user_identities_email_verified_check CHECK (email_verified OR email = '')
);
CREATE INDEX user_identities_user_id_idx ON healthos.user_identities(user_id);

CREATE TABLE healthos.user_profiles (
    user_id uuid PRIMARY KEY REFERENCES healthos.users(id) ON DELETE RESTRICT,
    display_name text NOT NULL DEFAULT '' CHECK (length(display_name) <= 120),
    given_name text NOT NULL DEFAULT '' CHECK (length(given_name) <= 80),
    family_name text NOT NULL DEFAULT '' CHECK (length(family_name) <= 80),
    email text NOT NULL DEFAULT '' CHECK (length(email) <= 254),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE healthos.application_sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES healthos.users(id) ON DELETE RESTRICT,
    token_digest bytea NOT NULL UNIQUE CHECK (octet_length(token_digest) = 32),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    revoked_at timestamptz,
    user_agent text NOT NULL DEFAULT '' CHECK (length(user_agent) <= 512),
    ip_address text NOT NULL DEFAULT '' CHECK (length(ip_address) <= 64),
    CHECK (expires_at > created_at),
    CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);
CREATE INDEX application_sessions_user_active_idx
    ON healthos.application_sessions(user_id, created_at DESC)
    WHERE revoked_at IS NULL;
CREATE INDEX application_sessions_expiry_idx
    ON healthos.application_sessions(expires_at);

CREATE TABLE healthos.oidc_login_transactions (
    id_digest bytea PRIMARY KEY CHECK (octet_length(id_digest) = 32),
    state_digest bytea NOT NULL CHECK (octet_length(state_digest) = 32),
    nonce text NOT NULL CHECK (length(nonce) BETWEEN 32 AND 128),
    pkce_verifier text NOT NULL CHECK (length(pkce_verifier) BETWEEN 43 AND 128),
    return_to text NOT NULL DEFAULT '/',
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oidc_login_transactions_expiry_idx ON healthos.oidc_login_transactions(expires_at);

REVOKE ALL ON healthos.users, healthos.user_identities, healthos.user_profiles,
    healthos.application_sessions, healthos.oidc_login_transactions FROM PUBLIC;
GRANT SELECT, INSERT ON healthos.users TO control_app;
GRANT SELECT, INSERT ON healthos.user_identities TO control_app;
GRANT UPDATE (email, email_verified, updated_at) ON healthos.user_identities TO control_app;
GRANT SELECT, INSERT ON healthos.user_profiles TO control_app;
GRANT UPDATE (display_name, given_name, family_name, email, updated_at) ON healthos.user_profiles TO control_app;
GRANT SELECT, INSERT ON healthos.application_sessions TO control_app;
GRANT UPDATE (last_seen_at, revoked_at) ON healthos.application_sessions TO control_app;
GRANT SELECT, INSERT, DELETE ON healthos.oidc_login_transactions TO control_app;
