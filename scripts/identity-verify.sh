#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(pwd)
umask 077
[[ -f .secrets/zitadel-provision.pat && ! -L .secrets/zitadel-provision.pat ]] || {
  echo "A private authorized development provisioning PAT is required for synthetic tests." >&2; exit 1;
}
[[ ! -e .secrets/zitadel-test-credentials.json && ! -L .secrets/zitadel-test-credentials.json ]] || {
  echo "Existing synthetic fixture requires reviewed cleanup before a new run." >&2; exit 1;
}
if [[ "${GITHUB_ACTIONS:-}" == true ]]; then
  port=$(docker compose port postgres 5432)
  [[ "$port" =~ ^127\.0\.0\.1:([0-9]+)$ ]] || { echo "CI database is not bound to loopback" >&2; exit 1; }
  port="${BASH_REMATCH[1]}"
  export HEALTHOS_TEST_CONTROL_DATABASE_URL="postgresql://control_app:$(cat .secrets/control_app)@127.0.0.1:$port/healthos_control?sslmode=disable"
  export HEALTHOS_TEST_CONTROL_CLEANUP_DATABASE_URL="postgresql://control_migrator:$(cat .secrets/control_migrator)@127.0.0.1:$port/healthos_control?sslmode=disable"
fi
: "${HEALTHOS_TEST_CONTROL_DATABASE_URL:?configure local synthetic runtime DSN}"
: "${HEALTHOS_TEST_CONTROL_CLEANUP_DATABASE_URL:?configure local synthetic cleanup DSN}"
export HEALTHOS_REQUIRE_LIVE_TESTS=1
export HEALTHOS_E2E_API_BASE=http://localhost:18080
export HEALTHOS_E2E_OIDC_ISSUER=http://localhost:18081
export HEALTHOS_E2E_IDENTITY_CREDENTIAL_FILE="$root/.secrets/zitadel-test-credentials.json"
export HEALTHOS_E2E_LOGIN_PAT_FILE="$root/.secrets/zitadel-test-login.pat"
cleanup() {
  local rc=$?
  trap - EXIT
  cd "$root"
  if ! python3 scripts/zitadel-provision.py cleanup; then
    rc=1
  fi
  rm -f -- .secrets/zitadel-test-login.pat
  exit "$rc"
}
trap cleanup EXIT
bash scripts/idp-copy-token.sh /zitadel/bootstrap/login-client.pat zitadel-test-login.pat
python3 scripts/zitadel-provision.py fixture
python3 scripts/zitadel-provision.py verify-fixture
python3 scripts/zitadel-provision.py verify-phone-fixture
python3 scripts/zitadel-provision.py verify-password-fixture
python3 scripts/zitadel-provision.py verify-mfa-fixture
cd backend/go
go test -race -count=1 -v ./tests/integration ./tests/security
