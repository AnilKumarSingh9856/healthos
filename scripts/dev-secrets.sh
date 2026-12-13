#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
names=(db_admin control_migrator control_app tenant_migrator tenant_app)
command -v openssl >/dev/null || { echo "openssl is required" >&2; exit 1; }
[[ ! -L .secrets ]] || { echo "Refusing symlinked .secrets" >&2; exit 1; }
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
  if docker volume inspect healthos_postgres_data >/dev/null 2>&1; then
    echo "Existing PostgreSQL volume: restore original secret files first." >&2
    exit 1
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
