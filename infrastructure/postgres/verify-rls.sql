\set ON_ERROR_STOP on
-- Only synthetic fixed UUIDs; all fixture data rolls back.
BEGIN;
DO $$
BEGIN
    IF (SELECT count(*) FROM healthos.dev_tenant_probe) <> 0 THEN
        RAISE EXCEPTION 'Missing context exposed rows';
    END IF;
END $$;
SELECT set_config('healthos.tenant_id','10000000-0000-4000-8000-000000000001',true);
INSERT INTO healthos.dev_tenant_probe VALUES ('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000001');
SELECT set_config('healthos.tenant_id','20000000-0000-4000-8000-000000000002',true);
INSERT INTO healthos.dev_tenant_probe VALUES ('20000000-0000-4000-8000-000000000002','30000000-0000-4000-8000-000000000001');
DO $$
DECLARE n integer;
BEGIN
    IF (SELECT count(*) FROM healthos.dev_tenant_probe) <> 1 OR
       EXISTS (SELECT 1 FROM healthos.dev_tenant_probe WHERE tenant_id='10000000-0000-4000-8000-000000000001') THEN
        RAISE EXCEPTION 'Cross-tenant visibility';
    END IF;
    UPDATE healthos.dev_tenant_probe SET probe_id='30000000-0000-4000-8000-000000000009' WHERE tenant_id='10000000-0000-4000-8000-000000000001';
    GET DIAGNOSTICS n = ROW_COUNT;
    IF n <> 0 THEN RAISE EXCEPTION 'Cross-tenant update'; END IF;
    BEGIN
        INSERT INTO healthos.dev_tenant_probe VALUES ('10000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000002');
        RAISE EXCEPTION 'Cross-tenant insert succeeded';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
END $$;
SELECT set_config('healthos.tenant_id','10000000-0000-4000-8000-000000000001',true);
DO $$
BEGIN
    IF (SELECT count(*) FROM healthos.dev_tenant_probe) <> 1 OR
       NOT EXISTS (SELECT 1 FROM healthos.dev_tenant_probe WHERE probe_id='30000000-0000-4000-8000-000000000001') THEN
        RAISE EXCEPTION 'Tenant A data altered';
    END IF;
END $$;
ROLLBACK;
DO $$
BEGIN
    IF NULLIF(current_setting('healthos.tenant_id', true),'') IS NOT NULL THEN
        RAISE EXCEPTION 'Transaction-local context leaked';
    END IF;
END $$;
BEGIN;
SELECT set_config('healthos.tenant_id','10000000-0000-4000-8000-000000000001',true);
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM healthos.dev_tenant_probe WHERE probe_id='30000000-0000-4000-8000-000000000001') THEN
        RAISE EXCEPTION 'Fixture rollback failed';
    END IF;
END $$;
ROLLBACK;
