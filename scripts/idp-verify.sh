#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
issuer=http://localhost:18081
command -v curl >/dev/null
command -v python3 >/dev/null
# Do not print response contents or credentials. Only public discovery/JWKS.
python3 - "$issuer" <<'PY'
import json, sys, time, urllib.request, urllib.parse
issuer = sys.argv[1]
expected_jwks = issuer + "/oauth/v2/keys"
# Local endpoint only; disable environment proxies and redirects.
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
class LocalRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        if urllib.parse.urlsplit(newurl)[:2] != urllib.parse.urlsplit(issuer)[:2]:
            raise ValueError("unexpected UI redirect")
        return super().redirect_request(req, fp, code, msg, headers, newurl)
ui_opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), LocalRedirect())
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
        for path in ("/ui/console", "/ui/v2/login/healthy"):
            with ui_opener.open(issuer + path, timeout=3) as response:
                if response.status != 200:
                    raise ValueError("identity UI did not respond")
        print("ZITADEL discovery issuer, JWKS, console and Login V2 health verified.")
        break
    except Exception as exc:
        if attempt == 59:
            sys.exit("ZITADEL public endpoint check failed: " + type(exc).__name__ + (" status=" + str(exc.code) if isinstance(exc, urllib.error.HTTPError) else ""))
        time.sleep(3)
PY
