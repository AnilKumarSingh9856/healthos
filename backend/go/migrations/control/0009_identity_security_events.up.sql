-- Narrow identity security history. No credentials, contact values, IP, user
-- agent or provider subject. The subject is not represented as the actor.
-- Full actor/provenance and disclosure audit belongs to TRUST-02.
CREATE TABLE healthos.identity_security_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL,
    identity_id uuid,
    session_id uuid,
    event_type text NOT NULL CHECK (event_type IN ('session_created','session_revoked','account_status_changed','identity_revoked')),
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    state text CHECK (state IS NULL OR state IN ('pending','active','suspended','closed','revoked'))
);
CREATE INDEX identity_security_events_user_time_idx ON healthos.identity_security_events(user_id, occurred_at DESC);
REVOKE ALL ON healthos.identity_security_events FROM PUBLIC, control_app;

-- Definer triggers append exactly when the corresponding database mutation
-- commits. A failed event insert aborts that mutation. No runtime write grant
-- on the history table and no user-controlled event text.
CREATE FUNCTION healthos.record_identity_security_event() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
    IF TG_TABLE_NAME = 'application_sessions' THEN
        IF TG_OP = 'INSERT' THEN
            INSERT INTO healthos.identity_security_events(user_id,identity_id,session_id,event_type)
            VALUES (NEW.user_id,NEW.user_identity_id,NEW.id,'session_created');
        ELSIF OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN
            INSERT INTO healthos.identity_security_events(user_id,identity_id,session_id,event_type,state)
            VALUES (NEW.user_id,NEW.user_identity_id,NEW.id,'session_revoked','revoked');
        END IF;
    ELSIF TG_TABLE_NAME = 'users' THEN
        IF OLD.status IS DISTINCT FROM NEW.status THEN
            INSERT INTO healthos.identity_security_events(user_id,event_type,state)
            VALUES (NEW.id,'account_status_changed',NEW.status);
        END IF;
    ELSIF TG_TABLE_NAME = 'user_identities' THEN
        IF OLD.status IS DISTINCT FROM NEW.status AND NEW.status = 'revoked' THEN
            INSERT INTO healthos.identity_security_events(user_id,identity_id,event_type,state)
            VALUES (NEW.user_id,NEW.id,'identity_revoked','revoked');
        END IF;
    END IF;
    RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION healthos.record_identity_security_event() FROM PUBLIC, control_app;
CREATE TRIGGER record_session_security_event AFTER INSERT OR UPDATE OF revoked_at ON healthos.application_sessions
    FOR EACH ROW EXECUTE FUNCTION healthos.record_identity_security_event();
CREATE TRIGGER record_account_security_event AFTER UPDATE OF status ON healthos.users
    FOR EACH ROW EXECUTE FUNCTION healthos.record_identity_security_event();
CREATE TRIGGER record_mapping_security_event AFTER UPDATE OF status ON healthos.user_identities
    FOR EACH ROW EXECUTE FUNCTION healthos.record_identity_security_event();

-- Explicit development maintenance only. A fixed minimum retention floor
-- prevents callers from requesting immediate deletion or deleting active rows.
-- Batches release locks promptly and concurrent invocations skip locked rows.
CREATE INDEX application_sessions_revoked_idx ON healthos.application_sessions(revoked_at) WHERE revoked_at IS NOT NULL;
CREATE FUNCTION healthos.purge_old_identity_sessions(p_owner uuid DEFAULT NULL) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE removed integer;
BEGIN
    WITH candidates AS (
        SELECT id FROM healthos.application_sessions
        WHERE (p_owner IS NULL OR user_id = p_owner)
          AND ((revoked_at IS NULL AND expires_at < now() - interval '30 days')
               OR (revoked_at < now() - interval '30 days'))
        ORDER BY COALESCE(revoked_at, expires_at), id
        LIMIT 500 FOR UPDATE SKIP LOCKED
    )
    DELETE FROM healthos.application_sessions s USING candidates c WHERE s.id=c.id;
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END $$;
REVOKE ALL ON FUNCTION healthos.purge_old_identity_sessions(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION healthos.purge_old_identity_sessions(uuid) TO control_app;
