#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
issuer=http://localhost:18081/realms/healthos-dev
command -v curl >/dev/null
command -v python3 >/dev/null
# Do not print response contents or credentials. Only public discovery/JWKS.
python3 - "$issuer" <<'PY'
import json, sys, time, urllib.request
issuer = sys.argv[1]
expected_jwks = issuer + "/protocol/openid-connect/certs"
# Local endpoint only; disable environment proxies and redirects.
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
def get(url):
    with opener.open(url, timeout=3) as response:
        return json.loads(response.read(1024*1024))
for attempt in range(60):
    try:
        discovery = get(issuer + "/.well-known/openid-configuration")
        if discovery.get("issuer") != issuer or discovery.get("jwks_uri") != expected_jwks:
            raise ValueError("unexpected discovery metadata")
        jwks = get(expected_jwks)
        if not any(k.get("kid") and k.get("kty") for k in jwks.get("keys", [])):
            raise ValueError("missing public signing keys")
        print("Development realm discovery, exact issuer and JWKS verified.")
        break
    except Exception:
        if attempt == 59:
            sys.exit("Keycloak discovery/JWKS check failed; inspect local logs privately.")
        time.sleep(3)
PY
