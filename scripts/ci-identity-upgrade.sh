#!/usr/bin/env bash
# Fresh disposable runners only. Never reset or delete an existing database.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ "${GITHUB_ACTIONS:-}" != true ]]; then
  [[ ${COMPOSE_PROJECT_NAME:-} =~ ^hos001-[a-z0-9]+$ && ${HEALTHOS_DISPOSABLE:-} == 1 &&
     ! -e .secrets && ! -L .secrets && ! -e .env && -z ${COMPOSE_FILE:-} ]] || {
    echo "Use a clean disposable checkout with an explicit hos001-<suffix> project" >&2
    exit 1
  }
  export COMPOSE_FILE=compose.yaml
  volumes=$(docker volume ls -q)
  if grep -Fxq "${COMPOSE_PROJECT_NAME}_postgres_data" <<< "$volumes"; then
    echo "Refusing an existing database volume" >&2
    exit 1
  fi
fi
export HEALTHOS_UID=$(id -u) HEALTHOS_GID=$(id -g)
make db-up
docker compose run --rm --no-deps db-provision
docker compose run --rm --no-deps -e HEALTHOS_CI_MIGRATION_FIXTURE=1 db-migrate --ci-through-control-0004
sql() {
  docker compose run --rm --no-deps -T --entrypoint bash db-migrate -c 'source /ops/common.sh; db_psql control_migrator healthos_control control_migrator --single-transaction --file=-'
}
sql <<'SQL'
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM healthos.users) OR EXISTS (SELECT 1 FROM healthos.schema_migrations WHERE version > 4) THEN
    RAISE EXCEPTION 'refusing nonempty upgrade fixture target';
  END IF;
END $$;
INSERT INTO healthos.users(id,status) VALUES('4dbaadad-6504-4c00-88a8-77ca7e770001','active');
INSERT INTO healthos.user_identities(id,user_id,issuer,subject,email,email_verified) VALUES
('4dbaadad-6504-4c00-88a8-77ca7e770002','4dbaadad-6504-4c00-88a8-77ca7e770001','https://first.synthetic.invalid','legacy-a','legacy@example.test',true),
('4dbaadad-6504-4c00-88a8-77ca7e770003','4dbaadad-6504-4c00-88a8-77ca7e770001','https://second.synthetic.invalid','legacy-b','legacy@example.test',true);
INSERT INTO healthos.user_profiles(user_id,display_name,given_name,family_name,email)
VALUES('4dbaadad-6504-4c00-88a8-77ca7e770001','Preserved Profile','Preserved','','legacy@example.test');
INSERT INTO healthos.application_sessions(id,user_id,token_digest,created_at,expires_at,last_seen_at)
VALUES('4dbaadad-6504-4c00-88a8-77ca7e770004','4dbaadad-6504-4c00-88a8-77ca7e770001',decode(repeat('ab',32),'hex'),now(),now()+interval '1 hour',now());
SQL
make db-verify
sql <<'SQL'
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM healthos.users WHERE id='4dbaadad-6504-4c00-88a8-77ca7e770001' AND public_id ~ '^usr-[0123456789abcdefghjkmnpqrstvwxyz]{16}$') THEN RAISE EXCEPTION 'public ID backfill failed'; END IF;
  IF (SELECT count(*) FROM healthos.user_identities WHERE user_id='4dbaadad-6504-4c00-88a8-77ca7e770001' AND linked_at IS NOT NULL) <> 2 THEN RAISE EXCEPTION 'multi-identity migration failed'; END IF;
  IF NOT EXISTS (SELECT 1 FROM healthos.application_sessions WHERE id='4dbaadad-6504-4c00-88a8-77ca7e770004' AND revoked_at IS NOT NULL AND user_identity_id IS NULL) THEN RAISE EXCEPTION 'ambiguous session was not revoked'; END IF;
  IF NOT EXISTS (SELECT 1 FROM healthos.user_profiles WHERE user_id='4dbaadad-6504-4c00-88a8-77ca7e770001' AND display_name='Preserved Profile' AND oidc_initialized) THEN RAISE EXCEPTION 'legacy profile preservation failed'; END IF;
  IF NOT EXISTS (SELECT 1 FROM healthos.user_contacts WHERE user_id='4dbaadad-6504-4c00-88a8-77ca7e770001' AND normalized_value='legacy@example.test' AND verified_identity_id IS NOT NULL) THEN RAISE EXCEPTION 'verified contact backfill failed'; END IF;
END $$;
SQL
echo "Populated 0004 to current identity migration verified."
