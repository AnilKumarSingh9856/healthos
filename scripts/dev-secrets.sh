#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
names=(db_admin control_migrator control_app tenant_migrator tenant_app)
command -v openssl >/dev/null || { echo "openssl is required" >&2; exit 1; }
[[ ! -L .secrets ]] || { echo "Refusing symlinked .secrets" >&2; exit 1; }
if [[ -e .secrets ]]; then
  [[ -d .secrets && -r .secrets && -w .secrets && -x .secrets ]] || {
    echo "Local secret directory is not an accessible directory." >&2
    exit 1
  }
fi
count=0
for name in "${names[@]}"; do
  f=".secrets/$name"
  [[ ! -L "$f" ]] || { echo "Refusing symlinked secret: $name" >&2; exit 1; }
  if [[ -e "$f" ]]; then
    [[ -f "$f" && -s "$f" ]] || { echo "Invalid secret file: $name" >&2; exit 1; }
    count=$((count+1))
  fi
done
if (( count == 0 )); then
  # Do not silently replace secrets for a previously initialized database.
  docker info >/dev/null
  command -v python3 >/dev/null || { echo "python3 is required to resolve the Compose volume name safely." >&2; exit 1; }
  if ! compose_config=$(docker compose config --format json 2>/dev/null); then
    echo "Could not resolve the Compose configuration; refusing to generate database credentials." >&2
    exit 1
  fi
  if ! postgres_volume=$(python3 -c 'import json,sys; print(json.load(sys.stdin)["volumes"]["postgres_data"]["name"])' <<< "$compose_config"); then
    echo "Could not resolve the Compose PostgreSQL volume name; refusing to generate database credentials." >&2
    exit 1
  fi
  [[ "$postgres_volume" =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]*$ ]] || {
    echo "Invalid Compose PostgreSQL volume name; refusing to generate database credentials." >&2
    exit 1
  }
  if ! volume_names=$(docker volume ls --quiet); then
    echo "Could not inspect Docker volumes; refusing to generate database credentials." >&2
    exit 1
  fi
  volume_exists=false
  while IFS= read -r volume_name; do
    if [[ "$volume_name" == "$postgres_volume" ]]; then
      volume_exists=true
      break
    fi
  done <<< "$volume_names"
  if [[ "$volume_exists" == true ]]; then
    # Compose declares all volumes together, so starting Kafka may create an
    # empty PostgreSQL volume before database secrets are generated. Permit
    # only a genuinely empty volume; failed inspection stays fail-closed.
    inspection_image=postgres:17.12-bookworm
    if ! docker image inspect "$inspection_image" >/dev/null 2>&1 &&
      ! docker image inspect apache/kafka:4.4.0 >/dev/null 2>&1; then
      echo "Cannot inspect existing PostgreSQL volume without a local helper image." >&2
      exit 1
    elif ! docker image inspect "$inspection_image" >/dev/null 2>&1; then
      inspection_image=apache/kafka:4.4.0
    fi
    set +e
    inspection_result=$(docker run --rm --network none \
      --mount "type=volume,src=${postgres_volume},dst=/data,readonly" \
      --entrypoint /bin/bash "$inspection_image" -ceu \
      'shopt -s dotglob nullglob; entries=(/data/*); if ((${#entries[@]} == 0)); then echo empty; else exit 10; fi' 2>/dev/null)
    inspection_status=$?
    set -e
    if (( inspection_status == 10 )); then
      echo "Existing PostgreSQL volume is not empty: restore original secret files first." >&2
      exit 1
    elif (( inspection_status != 0 )) || [[ "$inspection_result" != empty ]]; then
      echo "Could not verify whether the existing PostgreSQL volume is empty." >&2
      exit 1
    fi
  fi
  mkdir -p .secrets
  chmod 700 .secrets
  for name in "${names[@]}"; do
    (set -o noclobber; openssl rand -hex 32 > ".secrets/$name")
  done
elif (( count != ${#names[@]} )); then
  echo "Incomplete secret set: restore missing files; do not regenerate." >&2
  exit 1
fi
chmod 700 .secrets
for name in "${names[@]}"; do
  f=".secrets/$name"
  [[ $(cat "$f") =~ ^[0-9a-f]{64}$ ]] || { echo "Invalid secret format: $name" >&2; exit 1; }
  chmod 600 "$f"
done
echo "Local database secret files ready (values not displayed)."
