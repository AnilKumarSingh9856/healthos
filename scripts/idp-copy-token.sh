#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
[[ $# == 2 && -d .secrets && ! -L .secrets ]] || exit 2
case "$1:$2" in
  /zitadel/admin-bootstrap/provision.pat:zitadel-provision.pat|/zitadel/bootstrap/login-client.pat:zitadel-test-login.pat) ;;
  *) exit 2 ;;
esac
[[ ! -L ".secrets/$2" ]] || exit 1
tmp=$(mktemp -d .secrets/.token-copy.XXXXXX)
trap 'rm -f -- "$tmp/token"; rmdir -- "$tmp"' EXIT
docker compose --profile identity cp "zitadel:$1" "$tmp/token" >/dev/null 2>&1
[[ -f "$tmp/token" && ! -L "$tmp/token" && -s "$tmp/token" ]] || exit 1
chmod 600 "$tmp/token"
mv -f -- "$tmp/token" ".secrets/$2"
