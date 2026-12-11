# Build 00 threat model (review draft)
Scope: local synthetic native Go, PostgreSQL, Kafka and worker. No live users, credentials beyond development secrets, real records or public deployment.

| Threat | Boundary and controls | Evidence / residual risk |
|---|---|---|
| Unauthorized API access | Only health/readiness exposed on host loopback; future identity verification, deny-by-default policy | No product authentication yet |
| Tenant data disclosure | Separate DB roles and planes, RLS with FORCE on synthetic fixture, transaction-local context | SQL probe pending; DB role can set its own GUC, so trusted application boundary is mandatory; no tenant API yet |
| Secret leakage | Ignore local secret files, nonroot application UID, no connection errors returned | File permissions/Compose runtime unverified; Docker access is privileged |
| Duplicate/missing event effects | Atomic probe/outbox, claim lease fence, ack after publish, inbox/effect transaction, offsets after commit | Synthetic republish test pending; broker outage/crash/rebalance tests outstanding |
| Malformed event | Size and contract checks; quarantine hash and source coordinates | Schema compatibility, replay authorization and metrics outstanding |
| Broker access and replay | Internal network, explicit topic, synthetic-only plaintext | No production TLS/ACLs; network isolation does not establish authorization |
| Supply chain | Pinned direct dependencies/toolchain, CI govulncheck, image review | Authentic Go lock file, image digests, container scan and SBOM pending |
| Database/volume loss | Named volumes; migration checksum and restart tests | Backup/restore, RPO/RTO and rollback rehearsal pending |
| Privilege escalation | Separate runtime and migrator roles, capability drops, read-only API/worker | Runtime verification and production role splitting pending |

Review owners: engineering/security/product/clinical (not yet assigned). Classifications: synthetic only for this environment; future credentials = restricted, clinical and patient-identifiable data = highly restricted. Never publish clinical data in logs or general topics. No production readiness or compliance claim. 
