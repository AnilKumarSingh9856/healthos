#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
docker compose up -d --wait --wait-timeout 180 postgres
docker compose run --rm --no-deps db-provision
docker compose --profile identity run --rm --no-deps idp-provision
# Never stop another project's services during an isolated verification run.
project=$(docker compose config --format json | python3 -c 'import json,sys; print(json.load(sys.stdin)["name"])')
keycloak_ids=$(docker ps -q --filter "label=com.docker.compose.project=$project" --filter label=com.docker.compose.service=keycloak)
if [[ -n "$keycloak_ids" ]]; then docker stop $keycloak_ids >/dev/null; fi
if ! docker compose --profile identity up -d --wait --wait-timeout 240 zitadel zitadel-login zitadel-proxy; then
  # Do not dump unfiltered provider logs or credential-bearing inspect/config output.
  docker compose --profile identity ps zitadel zitadel-login zitadel-proxy >&2 || true
  for service in zitadel zitadel-login zitadel-proxy; do
    id=$(docker compose --profile identity ps -aq "$service")
    if [[ -n "$id" ]]; then
      docker inspect --format '{{.Name}} status={{.State.Status}} exit={{.State.ExitCode}} health={{if .State.Health}}{{.State.Health.Status}}{{end}}' "$id" >&2 || true
    fi
  done
  exit 1
fi
bash scripts/idp-verify.sh
# Bootstrap credentials are never mounted into the API or Login V2 container.
if [[ ! -s .secrets/zitadel-provision.pat && ! -s .secrets/zitadel-client-id ]]; then
  bash scripts/idp-copy-token.sh /zitadel/admin-bootstrap/provision.pat zitadel-provision.pat || {
    echo "Existing instance: supply an authorized development provisioning PAT privately in .secrets/zitadel-provision.pat." >&2
    exit 1
  }
fi
if [[ -s .secrets/zitadel-provision.pat ]]; then
  python3 scripts/zitadel-provision.py application
elif [[ ! -s .secrets/zitadel-client-id ]]; then
  echo "No verified ZITADEL OIDC client ID is available." >&2
  exit 1
fi
