#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
[[ $(id -u) != 0 && -d .secrets && ! -L .secrets ]] || { echo "Run make idp-secrets as the developer" >&2; exit 1; }
command -v openssl >/dev/null
names=(keycloak_db keycloak_admin)
count=0
for name in "${names[@]}"; do
  file=".secrets/$name"
  [[ ! -L "$file" ]] || { echo "Refusing symlinked secret" >&2; exit 1; }
  if [[ -e "$file" ]]; then
    [[ -f "$file" && -s "$file" ]] || exit 1
    count=$((count+1))
  fi
done
if (( count == 0 )); then
  for name in "${names[@]}"; do
    (set -o noclobber; openssl rand -hex 32 > ".secrets/$name")
  done
elif (( count != 2 )); then
  echo "Incomplete Keycloak secret set; restore original files." >&2
  exit 1
fi
for name in "${names[@]}"; do
  [[ $(cat ".secrets/$name") =~ ^[a-f0-9]{64}$ ]] || exit 1
  chmod 600 ".secrets/$name"
done
echo "Keycloak local secrets ready (values not displayed). Existing DB credentials are never reset automatically."
