# CORE-01 correction verification

The approved model and identifier design is preserved. This increment addresses actual implementation defects and introduces required synthetic integration verification. No new business modules or infrastructure services are authorized.

- Migration 0005 is preserved byte-for-byte. Its explicit corrected variant under control/revisions is selected only for unapplied version 5; existing original and corrected recorded checksums are accepted without rewriting either. Version 0007 converges both schemas. CI installs through 0004 in a fresh disposable database, inserts a multi-identity legacy fixture, upgrades and verifies preserved identity, contacts, profile and revoked ambiguous session.
- Application profile initialization is one-time; existing profiles are treated as initialized and explicit user edits prevent future bootstrap writes.
- Session creation and login timestamps are transactional; account and identity status are locked and checked. User/identity/session lock ordering and legacy INET mapping are explicit.
- Required live suites use restricted database roles, loopback-only endpoints, synthetic fixtures and fail if configuration is missing. Login V2 Session/Callback APIs exercise real provider authorization and token verification. Browser-rendering acceptance and production controls remain separate.
- The new ZITADEL provisioning credential is separate from the Login V2 credential and application runtime. A previously failed or initialized local database is preserved; do not drop it or regenerate its master key. A manually authorized PAT may be needed for existing installations.
- Results must be recorded from the actual CI run. No complete cutover or release claim is made by this document.
