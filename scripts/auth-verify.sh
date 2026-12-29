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
ln -s "$root/backend" backend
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
INSERT INTO identity.users(id,public_id,status) VALUES ('10000000-0000-4000-8000-000000000001','usr-0000000000000001','active');
SQL
    cp "$root/infrastructure/postgres/migrate.sh" infrastructure/postgres/
    ;;
  fresh) ;;
  *) exit 2 ;;
esac
make db-verify
make db-verify
if [[ ${1:-fresh} == populated ]]; then
  docker compose exec -T postgres psql -U postgres -d healthos_control -v ON_ERROR_STOP=1 <<'SQL'
SELECT 1 / (count(*)=1)::int FROM identity.users WHERE id='10000000-0000-4000-8000-000000000001' AND public_id='usr-0000000000000001';
SQL
fi
docker compose up --build -d --wait api
port=$(docker compose port api 8080)
python3 "$root/scripts/verify-health.py" --port "${port##*:}" --readiness 200
python3 "$root/scripts/verify-auth.py"
docker compose stop postgres
python3 "$root/scripts/verify-health.py" --port "${port##*:}" --readiness 503
