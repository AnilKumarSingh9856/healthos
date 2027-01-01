CREATE TABLE auth.password_recovery_challenges (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES auth.credentials(user_id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    consumed_at timestamptz,
    CHECK (consumed_at IS NULL OR consumed_at >= created_at)
);
CREATE INDEX password_recovery_challenges_recent
    ON auth.password_recovery_challenges(user_id, created_at DESC);
CREATE INDEX password_recovery_challenges_cleanup
    ON auth.password_recovery_challenges(created_at, expires_at, consumed_at);

CREATE TABLE auth.password_recovery_ip_buckets (
    endpoint text NOT NULL CHECK (endpoint IN ('forgot', 'reset')),
    peer_ip inet NOT NULL,
    tokens smallint NOT NULL CHECK (tokens BETWEEN 0 AND 30),
    last_refill_at timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    PRIMARY KEY (endpoint, peer_ip)
);
CREATE INDEX password_recovery_ip_buckets_last_seen
    ON auth.password_recovery_ip_buckets(last_seen_at, endpoint, peer_ip);
CREATE INDEX password_recovery_ip_buckets_endpoint_last_seen
    ON auth.password_recovery_ip_buckets(endpoint, last_seen_at, peer_ip);

GRANT SELECT, DELETE,
      INSERT (id, user_id, token_hash, expires_at),
      UPDATE (consumed_at)
    ON auth.password_recovery_challenges TO auth_app;
GRANT UPDATE (password_hash, credential_version) ON auth.credentials TO auth_app;
GRANT SELECT, DELETE,
      INSERT (endpoint, peer_ip, tokens, last_refill_at, last_seen_at),
      UPDATE (tokens, last_refill_at, last_seen_at)
    ON auth.password_recovery_ip_buckets TO auth_app;
