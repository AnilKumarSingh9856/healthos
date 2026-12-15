-- Timestamp of the most recent accepted provider phone observation.
-- It orders local observations, not the provider's historic verification date.
ALTER TABLE healthos.user_identities ADD COLUMN phone_observed_at timestamptz;
GRANT UPDATE (phone_observed_at) ON healthos.user_identities TO control_app;
GRANT UPDATE (revoked_at) ON healthos.user_contacts TO control_app;
