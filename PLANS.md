# Engineering plan

This file tracks public-safe engineering increments. Private requirements remain in their approved private location and must not be copied here or committed.

## Build 00 — foundation stabilization

- Build 00.1 on 2026-12-16 reproduced Actions run 49849770149 and corrected local ZITADEL callback registration. Fresh and repeat provisioning, all 17 required live tests, full lint, race checks, health contracts and Kafka recovery passed locally. Remote CI awaits an authorized push.
- The original developer database remains stopped at control 0006. The verified cold archive restored twice. Populated 0004 and 0006 upgrades through 0010 passed in isolation. Review the [upgrade and rollback procedure](docs/engineering/build-00.md#database-review-and-proposed-change-window) and obtain explicit approval before changing the original.
- Eight container image scans and CycloneDX inventories completed. High and critical findings, image digest enforcement, privilege and key management review, and durable backup controls remain release blockers.
- Production readiness and release approval remain open. See [Build 00 verification](docs/engineering/build-00.md) for evidence, limitations and outstanding checks.
- Development-only product implementation may proceed when explicitly authorized, with synthetic data and slice-specific design and verification. This does not close Build 00 or authorize staging/main promotion.

## Build 01 — CORE-01 Universal Identity

- Status: synthetic development CI passed at c8e50f3 (Actions 49480667463); live startup, OIDC provisioning, populated migrations and required identity tests verified. Remaining product/security acceptance and subsequent increment verification are open.
- Scope: permanent user IDs (new UUIDv7, existing UUIDv4) and public resource IDs per ADR 0011; trusted issuer/subject mappings; personal profile, contacts and account lifecycle; identity-bound server-side sessions; ZITADEL OIDC Authorization Code with PKCE; own-profile and session APIs.
- Exclusions: credentials/password storage, custom authentication or cryptography, tenant membership, clinical records, unrestricted administration, frontend, and production deployment.
- Design, contracts, schema, implementation, synthetic integration/security evidence and unresolved risks are recorded in the CORE-01 design and Build 01 engineering note.
- Reconcile behavior with the approved private functional requirements before marking the slice complete. Do not publish those requirements.
- The developer database already records original 0005. Preserve that checksum, existing UUIDs, contact provenance and safe session mappings. Do not start CORE-02 until CORE-01 review and applicable verification are complete.

## Promotion and release

- Keep work on `backend-dev` until the slice and applicable checks are reviewed.
- Promote to `staging` only by pull request after required verification and explicit approval.
- Promote to `main` only from staging with explicit live-release approval.
- Production readiness, security review, recovery evidence, infrastructure/image controls and regulatory/product approvals remain separate gates.

## CORE-01 correction increment
- Apply the idiomatic Go standards in AGENTS.md incrementally, not as a new foundation redesign.
- Correct profile initialization/constraints, contact verification, session creation and revocation consistency, and migration upgrade behavior.
- Preserve the original 0005 migration bytes and accept only the explicitly recorded corrected 0005 variant for new upgrades; 0007 converges both paths. No historical checksum is rewritten.
- See docs/engineering/core-01-correction.md for verified CI evidence and remaining gates. The private requirements were reviewed in the project context; no source text is committed. Registration, recovery/MFA, verified linking, provider-wide revocation and lifecycle audit/event integration need explicit acceptance evidence. Do not mark the module complete or promote prematurely.

## CORE-01 registration and verification
- First sequential functional increment: hosted registration route, verified-email callback gate, explicit development login policy, and synthetic real-provider verification-code regression tests. See docs/engineering/core-01-registration.md. CI evidence pending for this increment.
- Real email delivery/browser registration, phone verification, password recovery, MFA, linking, provider-session revocation, security events and retention remain open. Do not proceed to CORE-02 until acceptance review.

## CORE-01 phone contact increment
- Registration and synthetic email verification passed CI at c32de56 (run 49490058562).
- Add provider-hosted phone settings, verified phone observation synchronization, owner-only contact listing and migration 0008. See docs/engineering/core-01-phone-verification.md. Live verification pending; no SMS or privileged provider token in application runtime.
- Phone change/revocation is reflected on subsequent login. Live delivery, UI and abuse-control evidence are outstanding. Continue to password recovery only after reviewing the phone increment.

## CORE-01 remaining authentication work
- Owner deferred further phone verification. Retain f82492f's passing code and test baseline.
- Hosted recovery/security entry, provider password/TOTP verification, local rate limiting, transactional identity security history and explicit bounded development retention added. See docs/engineering/core-01-security-completion.md.
- Pending CI, passkeys and external identity linking browser/provider proof, provider-wide revocation propagation, actual email delivery, recovery-code acceptance, production abuse/retention policy and full audit integration. Do not claim full CORE-01 acceptance.

- Back-channel logout implementation and local provider configuration: signed notification, session binding digest, replay-safe tombstone and provider-termination integration test. Verified locally in Build 00.1. Await CI. Legacy sessions and full provider-wide credential-recovery revocation remain outstanding.

## CORE-01 user UUIDv7 amendment — 2026-12-17

- Approved and implemented for new `users.id` values only. [ADR 0011](docs/architecture/decisions/0011-identifiers.md#uuidv7-for-new-users) records the time-based ordering rationale and timestamp exposure. Index locality is a design goal. No performance benchmark was run.
- Resolve the verified provider mapping before creating an account. The shared `identifier.NewUUIDv7` delegates to the existing `google/uuid.NewV7()`. The domain accepts RFC-variant UUIDv4 and UUIDv7 user keys. Keep existing primary keys, foreign keys, PostgreSQL `uuid`, Go `uuid.UUID`, public IDs and all other identifier generators unchanged. No migration or dependency changes.
- Preserve the deprecated `/api/v1/me` UUID for existing clients. New references use `public_id`. A UUIDv7 can disclose generation time. Neither ID authorizes access.
- Local verification passed with Go 1.27.5. The race detector covered 93 top-level unit tests. Ten additional runs of concurrent UUID generation (4,096 IDs per run) and concurrent first sign-in passed. `make check`, `make lint` (v2.15.0), build, module verification, tidy diff and `govulncheck` v1.10.0 passed. The identity OpenAPI document differs only in the description of `MeData.id`. Both OpenAPI documents validated.
- Separate disposable Compose projects passed fresh installation and populated control 0004 → 0010 migration checks. The required race-enabled live suite passed 15 PostgreSQL and 3 ZITADEL tests with zero skips on the fresh stack. Tests covered UUIDv4 sign-in and related rows, UUIDv7 registration, immutable keys, 24 simultaneous resolutions of one mapping, session revocation and OIDC rejection cases. Synthetic provider cleanup passed.
- The original development database was untouched. Hosted CI, production readiness and promotion remain open. No CORE-02 work is authorized by this amendment.
