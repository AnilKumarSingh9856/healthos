#!/usr/bin/env bash
# Isolated development only. Never use an existing project or database.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
fixture=$(mktemp -d)
export COMPOSE_PROJECT_NAME="hosjwt$(openssl rand -hex 8)"
export HEALTHOS_UID=$(id -u) HEALTHOS_GID=$(id -g)
unset COMPOSE_FILE
cd "$fixture"
cp -r "$root"/{scripts,infrastructure,Makefile,compose.yaml} .
mkdir -p backend/go
cp -r "$root"/backend/go/{cmd,internal,tests,migrations,go.mod,go.sum,Dockerfile,.dockerignore} backend/go/
identity=backend/go/internal/modules/identity/migrations
auth=backend/go/internal/modules/auth/migrations
sed -i 's/127.0.0.1:18080:8080/127.0.0.1::8080/' compose.yaml
cleanup() {
  docker compose down -v --remove-orphans
  python3 -c 'import shutil,sys; shutil.rmtree(sys.argv[1])' "$fixture"
}
trap cleanup EXIT
case "${1:-fresh}" in
  populated)
    # Bootstrap the preceding schema using the unchanged migrations through 0012.
    sed -i 's| /modules/auth/\*.up.sql||' infrastructure/postgres/migrate.sh
    make db-init
    docker compose exec -T postgres psql -U postgres -d healthos_control -v ON_ERROR_STOP=1 <<'SQL'
SELECT 1 / (to_regclass('auth.credentials') IS NULL)::int;
INSERT INTO identity.users(id,public_id,status,created_at,updated_at)
VALUES ('10000000-0000-4000-8000-000000000001','usr-0000000000000001','active',
        '2020-01-02T03:04:05Z','2020-02-03T04:05:06Z');
SQL
    cp "$root/infrastructure/postgres/migrate.sh" infrastructure/postgres/
    mv "$auth/0014_email_registration.up.sql" .
    mv "$auth/0015_credential_version.up.sql" .
    mv "$auth/0016_password_recovery.up.sql" .
    mv "$identity/0017_identity_profile.up.sql" .
    make db-init
    docker compose exec -T postgres psql -U postgres -d healthos_control -v ON_ERROR_STOP=1 <<'SQL'
INSERT INTO auth.credentials(user_id,email_normalized,password_hash)
VALUES ('10000000-0000-4000-8000-000000000001','legacy@example.test','$argon2id$v=19$legacy');
SQL
    mv 0014_email_registration.up.sql "$auth/"
    make db-init
    docker compose exec -T postgres psql -U postgres -d healthos_control -v ON_ERROR_STOP=1 <<'SQL'
    INSERT INTO identity.users(id,public_id,status,created_at,updated_at)
    VALUES ('01930000-0000-7000-8000-000000000002','usr-0000000000000002','suspended',
            '2021-03-04T05:06:07Z','2021-04-05T06:07:08Z');
INSERT INTO auth.credentials(user_id,email_normalized,password_hash,email_verified_at)
VALUES ('01930000-0000-7000-8000-000000000002','verified-legacy@example.test',
        '$argon2id$v=19$legacy',now());
SQL
    mv 0015_credential_version.up.sql "$auth/"
    make db-init
    mv 0016_password_recovery.up.sql "$auth/"
    make db-init
    mv 0017_identity_profile.up.sql "$identity/"
    make db-init
    ;;
  fresh) ;;
  *) exit 2 ;;
esac
make db-verify
make db-verify
# Fixture migrations in the temporary project only. The earlier version
# must run first even though its directory sorts after Identity in the runner.
echo 'SELECT 1;' > "$identity/0013_duplicate.up.sql"
if docker compose run --rm -T db-migrate --verify >duplicate.log 2>&1; then
  echo "Duplicate version accepted" >&2
  exit 1
fi
grep -q 'Duplicate migration version control/0013' duplicate.log
mv "$identity/0013_duplicate.up.sql" duplicate.sql
echo 'CREATE TABLE auth.order_probe(id integer);' > "$auth/8999_order.up.sql"
echo 'DROP TABLE auth.order_probe;' > "$identity/9000_order.up.sql"
docker compose run --rm -T db-migrate

if [[ ${1:-fresh} == populated ]]; then
  docker compose exec -T postgres psql -U postgres -d healthos_control -v ON_ERROR_STOP=1 <<'SQL'
SELECT 1 / (
    count(*)=2
    AND bool_and(display_name IS NULL AND profile_version=1)
    AND bool_or(id='10000000-0000-4000-8000-000000000001'
                AND public_id='usr-0000000000000001'
                AND status='active'
                AND created_at='2020-01-02T03:04:05Z'
                AND updated_at='2020-02-03T04:05:06Z')
    AND bool_or(id='01930000-0000-7000-8000-000000000002'
                AND public_id='usr-0000000000000002'
                AND status='suspended'
                AND created_at='2021-03-04T05:06:07Z'
                AND updated_at='2021-04-05T06:07:08Z')
    AND (SELECT password_hash='$argon2id$v=19$legacy' AND email_verified_at IS NULL
         AND credential_version=1 FROM auth.credentials WHERE email_normalized='legacy@example.test')
    AND (SELECT password_hash='$argon2id$v=19$legacy' AND email_verified_at IS NOT NULL
         AND credential_version=1 FROM auth.credentials WHERE email_normalized='verified-legacy@example.test')
)::int
FROM identity.users
WHERE id IN ('10000000-0000-4000-8000-000000000001','01930000-0000-7000-8000-000000000002');
SQL
fi
docker compose up --build -d --wait api
port=$(docker compose port api 8080)
python3 "$root/scripts/verify-health.py" --port "${port##*:}" --readiness 200
python3 "$root/scripts/verify-auth.py"
port=$(docker compose port api 8080)
docker compose stop postgres
python3 "$root/scripts/verify-health.py" --port "${port##*:}" --readiness 503
docker compose up -d --wait postgres
# No published database port or developer DSN. Execute on the disposable
# server via its Unix socket, using the restricted roles for adapter calls.
(cd backend/go && go vet -tags authfixture ./internal/modules/auth/internal/adapters/postgres &&
  go vet -tags identityfixture ./internal/modules/identity/internal/adapters/postgres &&
  CGO_ENABLED=0 GOOS=linux go test -c -tags authfixture -o "$fixture/auth.test" ./internal/modules/auth/internal/adapters/postgres &&
  CGO_ENABLED=0 GOOS=linux go test -c -tags identityfixture -o "$fixture/identity.test" ./internal/modules/identity/internal/adapters/postgres)
docker compose cp auth.test postgres:/tmp/auth.test
docker compose cp identity.test postgres:/tmp/identity.test
docker compose exec -T postgres psql -U postgres -d healthos_control -v ON_ERROR_STOP=1 \
  -c 'CREATE TABLE public.disposable_auth_fixture (id integer)'
docker compose exec -T -e HEALTHOS_DISPOSABLE_AUTH=yes postgres /tmp/auth.test -test.v -test.count=3 -test.timeout=3m
docker compose exec -T -e HEALTHOS_DISPOSABLE_IDENTITY=yes postgres /tmp/identity.test -test.v -test.count=3 -test.timeout=3m
