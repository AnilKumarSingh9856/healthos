CREATE TABLE healthos.dev_delivery_observation (
    topic text NOT NULL,
    partition integer NOT NULL,
    record_offset bigint NOT NULL,
    event_id uuid NOT NULL REFERENCES healthos.dev_inbox(event_id),
    observed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (topic, partition, record_offset)
);
CREATE INDEX dev_delivery_observation_event ON healthos.dev_delivery_observation(event_id);
GRANT SELECT, INSERT ON healthos.dev_delivery_observation TO control_app;
