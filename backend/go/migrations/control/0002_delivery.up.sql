-- Synthetic-only delivery tables. Not a product identity or tenant schema.
CREATE TABLE healthos.dev_probe (
    event_id uuid PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE healthos.dev_outbox (
    event_id uuid PRIMARY KEY REFERENCES healthos.dev_probe(event_id),
    body bytea NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 8192),
    created_at timestamptz NOT NULL DEFAULT now(),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    lease_token uuid,
    lease_until timestamptz,
    published_at timestamptz,
    quarantined_at timestamptz,
    CHECK ((lease_token IS NULL) = (lease_until IS NULL)),
    CHECK (published_at IS NULL OR quarantined_at IS NULL)
);
CREATE INDEX dev_outbox_pending ON healthos.dev_outbox(next_attempt_at, created_at)
WHERE published_at IS NULL AND quarantined_at IS NULL;
CREATE TABLE healthos.dev_inbox (
    event_id uuid PRIMARY KEY,
    body_hash bytea NOT NULL CHECK (octet_length(body_hash) = 32),
    processed_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE healthos.dev_effect (
    event_id uuid PRIMARY KEY REFERENCES healthos.dev_inbox(event_id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE healthos.dev_quarantine (
    topic text NOT NULL,
    partition integer NOT NULL,
    record_offset bigint NOT NULL,
    body_hash bytea NOT NULL CHECK (octet_length(body_hash) = 32),
    reason text NOT NULL CHECK (reason IN ('invalid_event','event_conflict')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (topic, partition, record_offset)
);
GRANT SELECT, INSERT ON healthos.dev_probe TO control_app;
GRANT SELECT, INSERT, UPDATE ON healthos.dev_outbox TO control_app;
GRANT SELECT, INSERT ON healthos.dev_inbox, healthos.dev_effect, healthos.dev_quarantine TO control_app;
