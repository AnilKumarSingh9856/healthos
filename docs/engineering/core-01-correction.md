# CORE-01 correction verification

The approved model and identifier design is preserved. This increment addresses actual implementation defects and introduces required synthetic integration verification. No new business modules or infrastructure services are authorized.

- Migration 0005 is preserved byte-for-byte. Its explicit corrected variant under control/revisions is selected only for unapplied version 5; existing original and corrected recorded checksums are accepted without rewriting either. Version 0007 converges both schemas. CI installs through 0004 in a fresh disposable database, inserts a multi-identity legacy fixture, upgrades and verifies preserved identity, contacts, profile and revoked ambiguous session.
- Application profile initialization is one-time; existing profiles are treated as initialized and explicit user edits prevent future bootstrap writes.
- Session creation and login timestamps are transactional; account and identity status are locked and checked. User/identity/session lock ordering and legacy INET mapping are explicit.
- Required live suites use restricted database roles, loopback-only endpoints, synthetic fixtures and fail if configuration is missing. Login V2 Session/Callback APIs exercise real provider authorization and token verification. Browser-rendering acceptance and production controls remain separate.
- The new ZITADEL provisioning credential is separate from the Login V2 credential and application runtime. A previously failed or initialized local database is preserved; do not drop it or regenerate its master key. A manually authorized PAT may be needed for existing installations.
- Results must be recorded from the actual CI run. No complete cutover or release claim is made by this document.

## Verified synthetic development evidence

Commit `c8e50f3f6b35f7ef4678e9939bf453df29140375`, [Actions run 49480667463](https://github.com/AnilKumarSingh9856/healthos/actions/runs/49480667463), 2026-12-15: completed successfully. Logs confirm Go/race/build/vulnerability checks, populated 0004 upgrade with multiple mappings, role isolation, Kafka publish/replay, provider startup, generated client provisioning, API health/readiness and required live tests (10 PostgreSQL identity tests, 3 ZITADEL security tests). The synthetic provider fixture was removed. This evidence is for that commit and disposable CI environment, not the existing local database or production.

The subsequent increment adds owner-scoped sign-out of all existing local application sessions and a minimal validated principal context for future modules. It requires its own CI evidence. Upstream session revocation/recovery propagation, verified self-registration policy, real verification delivery, recovery and MFA acceptance, explicit identity linking and lifecycle audit/event integration remain open. Do not conflate local logout with provider-wide sign-out. No private requirement document is published.
