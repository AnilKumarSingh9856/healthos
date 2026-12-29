#!/usr/bin/env bash
# Isolated liveness and unconfigured readiness check. No volumes or credentials.
set -euo pipefail
cd "$(dirname "$0")/.."
docker compose build api
image=$(docker compose config --images api)
if output=$(timeout 15 docker run --rm --network none -e HEALTHOS_ENVIRONMENT=production "$image" 2>&1); then
  echo "Production startup was unexpectedly accepted." >&2
  exit 1
else
  [[ $? == 1 && "$output" == "configuration invalid" ]]
fi
fixture=$(docker run --detach --read-only --cap-drop ALL --security-opt no-new-privileges \
  --publish 127.0.0.1::8080 --env HEALTHOS_HTTP_ADDRESS=:8080 "$image")
cleanup() {
  docker stop -t 15 "$fixture" >/dev/null
  docker rm "$fixture" >/dev/null
}
trap cleanup EXIT
address=$(docker port "$fixture" 8080/tcp)
[[ "$address" =~ ^127\.0\.0\.1:([0-9]+)$ ]]
python3 scripts/verify-health.py --port "${BASH_REMATCH[1]}" --readiness 503
docker exec "$fixture" /healthos-api healthcheck
docker stop -t 15 "$fixture" >/dev/null
[[ $(docker inspect --format '{{.State.ExitCode}}' "$fixture") == 0 ]]
echo "Container healthcheck and graceful SIGTERM shutdown passed."
