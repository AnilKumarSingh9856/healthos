-- A durable provider-session marker serializes issuance with signed logout
-- notifications, even when a notification arrives before application login.
-- Only a digest of issuer, subject and upstream sid is stored, not a token.
CREATE TABLE healthos.provider_session_markers (
    digest bytea PRIMARY KEY CHECK (octet_length(digest)=32),
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz
);
REVOKE ALL ON healthos.provider_session_markers FROM PUBLIC;
GRANT SELECT, INSERT ON healthos.provider_session_markers TO control_app;
GRANT UPDATE (revoked_at) ON healthos.provider_session_markers TO control_app;

ALTER TABLE healthos.application_sessions
    ADD COLUMN provider_session_digest bytea REFERENCES healthos.provider_session_markers(digest);
CREATE INDEX application_sessions_provider_idx ON healthos.application_sessions(provider_session_digest)
    WHERE provider_session_digest IS NOT NULL AND revoked_at IS NULL;
-- Legacy sessions have no trustworthy sid and remain governed by local expiry
-- and local revocation; no historical session binding is invented.
