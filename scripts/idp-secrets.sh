#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
[[ $(id -u) != 0 && -d .secrets && ! -L .secrets ]] || { echo "Run make idp-secrets as the developer" >&2; exit 1; }
command -v openssl >/dev/null
names=(zitadel_db zitadel_admin zitadel_masterkey zitadel_login_cookie)
count=0
for name in "${names[@]}"; do
  file=".secrets/$name"
  [[ ! -L "$file" ]] || { echo "Refusing symlinked secret" >&2; exit 1; }
  if [[ -e "$file" ]]; then [[ -f "$file" && -s "$file" ]] || exit 1; count=$((count+1)); fi
done
if (( count == 0 )); then
  openssl rand -hex 32 > .secrets/zitadel_db
  { printf "Ha1!"; openssl rand -hex 32 | tr -d "\n"; } > .secrets/zitadel_admin
  openssl rand -hex 16 | tr -d "\n" > .secrets/zitadel_masterkey
  openssl rand -base64 32 > .secrets/zitadel_login_cookie
elif (( count != ${#names[@]} )); then
  echo "Incomplete ZITADEL secret set; restore the original files. Secrets are never replaced automatically." >&2
  exit 1
fi
[[ $(cat .secrets/zitadel_db) =~ ^[a-f0-9]{64}$ ]]
[[ $(wc -c < .secrets/zitadel_masterkey) -eq 32 ]]
[[ $(cat .secrets/zitadel_masterkey) =~ ^[a-f0-9]{32}$ ]]
[[ $(wc -c < .secrets/zitadel_login_cookie) -ge 32 ]]
[[ $(wc -c < .secrets/zitadel_admin) -ge 8 ]]
for name in "${names[@]}"; do chmod 600 ".secrets/$name"; done
printf "ZITADEL_SESSION_COOKIE_SECRET=%s\n" "$(cat .secrets/zitadel_login_cookie)" > .secrets/zitadel-login.env
chmod 600 .secrets/zitadel-login.env
{
  printf 'Database:\n  postgres:\n    DSN: postgresql://zitadel_app:%s@postgres:5432/healthos_zitadel?sslmode=disable\n' "$(cat .secrets/zitadel_db)"
} > .secrets/zitadel_runtime.yaml
{
  printf 'FirstInstance:\n  Org:\n    Name: HealthOS Development\n    Human:\n      UserName: healthos-admin\n      FirstName: HealthOS\n      LastName: Development Admin\n      Email:\n        Address: admin@healthos.localhost\n        Verified: true\n      Password: %s\n      PasswordChangeRequired: true\n' "$(cat .secrets/zitadel_admin)"
  printf '    Machine:\n      Pat:\n        ExpirationDate: "%s"\n' "$(date -u -d '+7 days' +%Y-%m-%dT%H:%M:%SZ)"
} > .secrets/zitadel_steps.yaml
chmod 600 .secrets/zitadel_runtime.yaml .secrets/zitadel_steps.yaml
echo "ZITADEL development secrets ready (values not displayed). The persistent master key and existing credentials are never regenerated."
