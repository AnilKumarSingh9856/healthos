# Engineering plan

This file tracks public-safe engineering increments. Private requirements remain in their approved private location and must not be copied here or committed.

## Build 00 — foundation stabilization

- Status: local engineering checks and GitHub Actions passed on `backend-dev` (2026-12-13).
- Production readiness and release approval remain open. See [Build 00 verification](docs/engineering/build-00.md) for evidence, limitations and outstanding checks.
- Development-only product implementation may proceed when explicitly authorized, with synthetic data and slice-specific design and verification. This does not close Build 00 or authorize staging/main promotion.

## Build 01 — CORE-01 Universal Identity

- Status: development implementation in progress; ZITADEL provider cutover and additive CORE-01 identifier/profile/contact migration are under review. Live startup and OIDC application provisioning remain unverified.
- Scope: permanent UUIDv4 internal IDs and public resource IDs per ADR 0011; trusted issuer/subject mappings; personal profile, contacts and account lifecycle; identity-bound server-side sessions; ZITADEL OIDC Authorization Code with PKCE; own-profile and session APIs.
- Exclusions: credentials/password storage, custom authentication or cryptography, tenant membership, clinical records, unrestricted administration, frontend, and production deployment.
- Design, contracts, schema, implementation, synthetic integration/security evidence and unresolved risks are recorded in the CORE-01 design and Build 01 engineering note.
- Reconcile behavior with the approved private functional requirements before marking the slice complete. Do not publish those requirements.
- Apply and verify migration `0005_identity_identifiers` only after the local control database is backed up; preserve existing UUIDs, contact provenance and safe session mappings. Do not start CORE-02 until CORE-01 review and applicable verification are complete.

## Promotion and release

- Keep work on `backend-dev` until the slice and applicable checks are reviewed.
- Promote to `staging` only by pull request after required verification and explicit approval.
- Promote to `main` only from staging with explicit live-release approval.
- Production readiness, security review, recovery evidence, infrastructure/image controls and regulatory/product approvals remain separate gates.

## CORE-01 correction increment
- Apply the idiomatic Go standards in AGENTS.md incrementally, not as a new foundation redesign.
- Correct profile initialization/constraints, contact verification, session creation and revocation consistency, and migration upgrade behavior.
- Preserve the original 0005 migration bytes and accept only the explicitly recorded corrected 0005 variant for new upgrades; 0007 converges both paths. No historical checksum is rewritten.
- ZITADEL startup, supported application provisioning, actual Login V2 authentication, mandatory live integration evidence and review of private requirements remain acceptance gates. Do not mark this increment complete merely because unit tests pass.
