-- Synthetic isolation test fixture, not a patient or clinical table.
CREATE TABLE healthos.dev_tenant_probe (
    tenant_id uuid NOT NULL,
    probe_id uuid NOT NULL,
    PRIMARY KEY (tenant_id, probe_id)
);
ALTER TABLE healthos.dev_tenant_probe ENABLE ROW LEVEL SECURITY;
ALTER TABLE healthos.dev_tenant_probe FORCE ROW LEVEL SECURITY;
CREATE POLICY dev_tenant_scope ON healthos.dev_tenant_probe TO tenant_app
    USING (tenant_id = NULLIF(current_setting('healthos.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('healthos.tenant_id', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON healthos.dev_tenant_probe TO tenant_app;
