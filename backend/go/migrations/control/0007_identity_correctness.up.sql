-- Forward repair for both original and corrected 0005 histories.
ALTER TABLE healthos.user_profiles
    DROP CONSTRAINT user_profiles_given_name_check,
    DROP CONSTRAINT user_profiles_family_name_check,
    DROP CONSTRAINT user_profiles_display_name_check,
    ADD COLUMN oidc_initialized boolean NOT NULL DEFAULT true;
-- Existing profiles are treated as initialized to preserve user-edited values.
ALTER TABLE healthos.user_profiles ALTER COLUMN oidc_initialized SET DEFAULT false;
GRANT UPDATE (oidc_initialized) ON healthos.user_profiles TO control_app;
-- Only the trusted provider synchronization adapter writes these columns.
GRANT UPDATE (verified_at, verified_identity_id) ON healthos.user_contacts TO control_app;
ALTER TABLE healthos.users ADD CONSTRAINT users_positive_version CHECK (version > 0);
ALTER TABLE healthos.user_profiles ADD CONSTRAINT user_profiles_positive_version CHECK (version > 0);
