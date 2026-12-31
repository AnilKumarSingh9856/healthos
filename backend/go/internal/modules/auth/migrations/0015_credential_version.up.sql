ALTER TABLE auth.credentials
    ADD COLUMN credential_version bigint NOT NULL DEFAULT 1,
    ADD CONSTRAINT credentials_credential_version_positive
        CHECK (credential_version > 0);

GRANT SELECT (credential_version) ON auth.credentials TO auth_app;
