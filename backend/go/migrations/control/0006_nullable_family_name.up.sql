-- Family name is optional in many naming conventions. Existing values are
-- preserved; callers can now explicitly clear the field for single-name users.
ALTER TABLE healthos.user_profiles
    ALTER COLUMN family_name DROP NOT NULL;
