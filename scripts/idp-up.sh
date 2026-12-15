#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
docker compose up -d --wait --wait-timeout 180 postgres
docker compose run --rm --no-deps db-provision
docker compose --profile identity run --rm --no-deps idp-provision
keycloak_ids=$(docker ps -q --filter label=com.docker.compose.project=healthos --filter label=com.docker.compose.service=keycloak)
if [[ -n "$keycloak_ids" ]]; then docker stop $keycloak_ids >/dev/null; fi
docker compose --profile identity up -d --wait --wait-timeout 240 zitadel zitadel-login zitadel-proxy
bash scripts/idp-verify.sh
