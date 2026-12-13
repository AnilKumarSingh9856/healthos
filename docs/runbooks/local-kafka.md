# Local Kafka foundation runbook
Prerequisites: Docker Compose, bash, make, timeout and flock on Linux. No host Java or Kafka installation required. Synthetic development only.

From a reconciled backend-dev checkout:
```sh
make kafka-up
make kafka-init
make kafka-verify
make kafka-verify-restart
make kafka-status
```

kafka-init declares and checks one controlled probe topic. kafka-verify writes two unique synthetic JSON records and reads them back at exact offsets in partition 0, asserting count, payload and ordering. kafka-verify-restart repeats the check after explicitly recreating the broker container without removing its named volume. Run only when no other writers use the synthetic topic; a host file lock serializes these scripts. No clinical data or real tenants allowed. The test checks acknowledged broker records, not fsync after host power loss or multi-broker availability.

Inspect logs privately with `docker compose --profile events logs kafka`; inspect the pulled image digest and JRE version, compare security advisories and record exact results. Healthcheck queries Kafka metadata; it is not a guarantee of business delivery. Topic retention is bounded by time/bytes per partition, not a hard storage cap. Monitor disk usage. Use `make kafka-stop` to stop without deleting data; never prune or remove volumes without approval. No external Kafka port. Do not change cluster ID for an existing volume.

The JVM image needs the temporary upstream JRE mitigation configured in compose.yaml. Review current security advisories and fixed JRE availability before any non-development use. No staging or production broker is configured here.

Verification note (2026-12-13): Compose validation, broker start, topic configuration, acknowledged publish/exact partition replay, and record persistence across broker-container recreation passed. The end-to-end outbox/inbox duplicate-effect check also passed with one durable effect. Shell/JSON syntax checks passed. Image digest/security scan, measured resource use, independent schema validation, host-power-loss durability, multi-broker and outage/rebalance recovery remain unverified.
