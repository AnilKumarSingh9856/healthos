# CORE-01 phone contact verification

The preceding registration and email-code increment passed CI on c32de56, Actions run 49490058562, including 11 PostgreSQL and 3 live ZITADEL tests. Actual mail delivery/browser acceptance remain open.

## Architecture
- Use ZITADEL self-service at /ui/console/users/me for adding, changing, resending, removing and verifying a phone. No application service PAT, OTP storage, or SMS gateway is introduced. See https://zitadel.com/docs/concepts/features/selfservice and https://zitadel.com/docs/apis/openidoauth/scopes.
- Add the OIDC phone scope and always read the exact subject-bound UserInfo document. A verified phone is normalized and observed using existing user_contacts; unverified, invalid or absent phone values retire previous proof for that mapping. A phone value never links accounts or grants access.
- A short database transaction locks the account and mapping, orders observations and atomically retires/records proof. Shared phone numbers across accounts remain valid. No other mapping's proof is overwritten. Existing identifiers and migration history remain intact.
- GET /api/v1/me/contacts provides an owner-only contact projection. GET /api/v1/me/contact-settings redirects to the fixed configured self-service path. The provider manages the phone and its codes; HealthOS does not expose direct phone mutation or code-return endpoints.
- verified_at is the time HealthOS first observed proof, not the provider verification date. Phone synchronization occurs on login, not continuously, and local observation ordering is not an upstream revision or cross-host clock guarantee. Do not use this snapshot as a current authentication factor.
- Synthetic provider regression now tests wrong codes, resend, expiry (15-second lifetime in disposable CI only), replay and changing the number before completing verification. The live OIDC test checks the resulting verified contact in HealthOS. Actual SMS delivery, provider resend cooldown/abuse limits and self-service browser behavior remain required acceptance evidence. No SMS service is enabled. CI evidence for new code is pending.
