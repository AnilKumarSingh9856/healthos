"""Local development provisioning via ZITADEL's published management and user APIs.

No credentials are passed on command lines, emitted in errors, or mounted in HealthOS.
This script intentionally refuses non-local endpoints and does not edit provider tables.
"""
import base64
import hashlib
import hmac
import json
import os
import pathlib
import re
import secrets
import sys
import time
import urllib.error
import urllib.request
import uuid

ROOT = pathlib.Path(__file__).resolve().parent.parent
SECRET = ROOT / ".secrets"
ISSUER = "http://localhost:18081"
CALLBACK = "http://localhost:18080/api/v1/auth/callback"
LOGOUT_CALLBACK = "http://198.51.100.2:8080/api/v1/auth/backchannel-logout"
PROJECT = "HealthOS Development API"
APP = "HealthOS Web PKCE"


class ProvisionError(Exception):
    pass


class ProviderHTTPError(ProvisionError):
    def __init__(self, status, method, path, diagnostic=""):
        self.status = status
        operation = "OIDC application creation" if path.endswith("/apps/oidc") else "provider request"
        super().__init__(f"{method} {operation} returned HTTP {status}{diagnostic}")


def provider_diagnostic(response):
    # Only translate known validation IDs. Messages, paths and bodies may contain secrets.
    try:
        data = json.loads(response.read(16384))
    except (OSError, ValueError, RecursionError):
        return ""
    if not isinstance(data, dict):
        return ""
    details = data.get("details")
    message = data.get("message")
    if (isinstance(details, list) and any(
        isinstance(item, dict) and item.get("id") == "PROJECT-msNebo" for item in details
    )) or (isinstance(message, str) and "(PROJECT-msNebo)" in message):
        return " (PROJECT-msNebo: blocked back-channel logout URL)"
    return ""


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def read_secret(name):
    path = SECRET / name
    if path.is_symlink() or not path.is_file() or path.stat().st_mode & 0o077:
        raise ProvisionError("missing or insecure local credential file: " + name)
    return path.read_text().strip()


def write_secret(name, value):
    path = SECRET / name
    if path.is_symlink():
        raise ProvisionError("refusing symlinked credential file")
    tmp = SECRET / (".tmp-" + secrets.token_hex(16))
    try:
        fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(fd, "w") as stream:
            stream.write(value + "\n")
        os.replace(tmp, path)
    finally:
        tmp.unlink(missing_ok=True)


def call(method, path, payload=None, credential="zitadel-provision.pat"):
    if not path.startswith("/") or path.startswith("//"):
        raise ProvisionError("invalid provider path")
    headers = {"Authorization": "Bearer " + read_secret(credential), "Content-Type": "application/json"}
    req = urllib.request.Request(ISSUER + path, None if payload is None else json.dumps(payload).encode(), headers, method=method)
    try:
        with OPENER.open(req, timeout=10) as response:
            return json.loads(response.read(2 << 20) or b"{}")
    except urllib.error.HTTPError as exc:
        with exc:
            raise ProviderHTTPError(exc.code, method, path, provider_diagnostic(exc)) from None
    except (OSError, ValueError):
        raise ProvisionError("provider API unavailable or returned invalid JSON") from None


def unique_named(items, name):
    matches = [item for item in items if item.get("name") == name]
    if len(matches) > 1:
        raise ProvisionError("ambiguous existing development resource: " + name)
    return matches[0] if matches else None


def named(path, name):
    # Exact server-side name query avoids pagination-driven duplicate creation.
    response = call("POST", path, {"query": {"limit": 100}, "queries": [{"nameQuery": {"name": name, "method": "TEXT_QUERY_METHOD_EQUALS"}}]})
    return unique_named(response.get("result", []), name)


def application():
    org = call("GET", "/management/v1/orgs/me").get("org", {})
    if org.get("name") != "HealthOS Development":
        raise ProvisionError("provisioning PAT is not scoped to the expected development organization")
    policy = call("GET", "/management/v1/policies/login").get("policy", {})
    if policy.get("allowRegister") is not True:
        raise ProvisionError("development self-registration is disabled; review the organization login policy in the console")
    projects = "/management/v1/projects"
    project = named(projects + "/_search", PROJECT)
    if not project:
        result = call("POST", projects, {"name": PROJECT, "projectRoleAssertion": False, "projectRoleCheck": False, "hasProjectCheck": False})
        project = {"id": result["id"]}
    project_id = project.get("id", "")
    if not re.fullmatch(r"[0-9]+", project_id):
        raise ProvisionError("invalid project identifier")
    apps = projects + "/" + project_id + "/apps"
    app = named(apps + "/_search", APP)
    wanted = {
        "redirectUris": [CALLBACK],
        "responseTypes": ["OIDC_RESPONSE_TYPE_CODE"],
        "grantTypes": ["OIDC_GRANT_TYPE_AUTHORIZATION_CODE"],
        "appType": "OIDC_APP_TYPE_USER_AGENT",
        "authMethodType": "OIDC_AUTH_METHOD_TYPE_NONE",
        "devMode": True,
        "loginVersion": {"loginV2": {}},
        "backChannelLogoutUri": LOGOUT_CALLBACK,
    }
    if app is None:
        result = call("POST", apps + "/oidc", {"name": APP, **wanted})
        if not result.get("clientId"):
            raise ProvisionError("provider did not return an OIDC client identifier")
        # Read back the projected configuration; no blind retry of creation.
        for _ in range(30):
            app = named(apps + "/_search", APP)
            if app:
                break
            time.sleep(1)
    if not app or app.get("state") != "APP_STATE_ACTIVE":
        raise ProvisionError("OIDC application is not active or visible")
    cfg = app.get("oidcConfig", {})
    # Check the exact redirect, flow, client authentication and development policy.
    for key in ("redirectUris", "responseTypes", "grantTypes", "appType", "authMethodType", "devMode", "backChannelLogoutUri"):
        if cfg.get(key) != wanted[key]:
            raise ProvisionError("existing OIDC configuration differs: " + key)
    client_id = cfg.get("clientId", "")
    if not re.fullmatch(r"[A-Za-z0-9@._-]{1,200}", client_id):
        raise ProvisionError("invalid provider-generated OIDC client ID")
    write_secret("zitadel-client-id", client_id)
    print("Verified local HealthOS OIDC application configuration.")


def fixture():
    if (SECRET / "zitadel-test-credentials.json").exists():
        raise ProvisionError("synthetic fixture file exists; clean it before creating another")
    org = call("GET", "/management/v1/orgs/me").get("org", {})
    if org.get("name") != "HealthOS Development" or not org.get("id"):
        raise ProvisionError("unexpected development organization")
    user_id = str(uuid.uuid4())
    username = "healthos-e2e-" + uuid.uuid4().hex
    email = username + "@example.invalid"
    password = "Ha1!" + secrets.token_hex(24)
    # Retain only this generated fixture identity for deterministic cleanup.
    write_secret("zitadel-test-credentials.json", json.dumps({"user_id": user_id, "username": username, "email": email, "password": password}))
    result = call("POST", "/v2/users/human", {"userId": user_id, "username": username, "organization": {"orgId": org["id"]}, "profile": {"givenName": "Synthetic", "familyName": "HealthOS"}, "email": {"email": email, "returnCode": {}}, "password": {"password": password, "changeRequired": False}})
    if result.get("userId") != user_id:
        raise ProvisionError("synthetic user creation returned unexpected ID")
    code = result.get("emailCode")
    if not isinstance(code, str) or not code or len(code) > 20:
        raise ProvisionError("provider did not return a synthetic verification code")
    # Return-code mode is restricted to this synthetic fixture; no email is sent.
    # Keep the code in the same private file until the verification test consumes it.
    write_secret("zitadel-test-credentials.json", json.dumps({"user_id": user_id, "username": username, "email": email, "password": password, "email_code": code}))
    print("Created an unverified synthetic identity fixture.")


def synthetic_fixture():
    info = json.loads(read_secret("zitadel-test-credentials.json"))
    uid = str(uuid.UUID(info["user_id"]))
    if not re.fullmatch(r"healthos-e2e-[a-f0-9]{32}@example\.invalid", info.get("email", "")):
        raise ProvisionError("refusing non-synthetic verification")
    return info, "/v2/users/" + uid


def wait_contact(user_path, kind, value, expected):
    for _ in range(30):
        try:
            user = call("GET", user_path).get("user", {})
        except ProviderHTTPError as exc:
            if exc.status != 404:
                raise
            time.sleep(1)
            continue
        contact = user.get("human", {}).get(kind, {})
        if contact.get(kind) == value and bool(contact.get("isVerified", False)) == expected:
            return
        time.sleep(1)
    raise ProvisionError("synthetic " + kind + " verification state did not converge")


def reject_code(path, value, statuses):
    try:
        call("POST", path, {"verificationCode": value})
    except ProviderHTTPError as exc:
        if exc.status in statuses:
            return
        raise
    raise ProvisionError("provider accepted an invalid, expired or replayed verification code")


def wrong_code(code):
    return ("1" if code[0] == "0" else "0") + code[1:]


def verify_fixture():
    info, user_path = synthetic_fixture()
    code = info.get("email_code")
    if not isinstance(code, str) or not code or len(code) > 20:
        raise ProvisionError("missing synthetic verification code")
    verify_path = user_path + "/email/verify"
    wait_contact(user_path, "email", info["email"], False)
    reject_code(verify_path, wrong_code(code), (400,))
    wait_contact(user_path, "email", info["email"], False)
    call("POST", verify_path, {"verificationCode": code})
    wait_contact(user_path, "email", info["email"], True)
    reject_code(verify_path, code, (400, 404, 412))
    info.pop("email_code")
    write_secret("zitadel-test-credentials.json", json.dumps(info))
    print("Provider email verification passed: unverified, wrong code rejected, valid code accepted, replay rejected.")


def verify_phone_fixture():
    # Use reserved fictional NANP numbers only. Return-code mode is confined
    # to the generated synthetic account; the runtime API cannot use it.
    info, user_path = synthetic_fixture()
    wait_contact(user_path, "email", info["email"], True)
    first, second = "+12025550101", "+12025550102"
    phone_path = user_path + "/phone"
    verify_path = phone_path + "/verify"

    def generated_code(path, payload):
        code = call("POST", path, payload).get("verificationCode")
        if not isinstance(code, str) or not code or len(code) > 20:
            raise ProvisionError("provider did not return a synthetic phone code")
        return code

    code = generated_code(phone_path, {"phone": first, "returnCode": {}})
    wait_contact(user_path, "phone", first, False)
    reject_code(verify_path, wrong_code(code), (400,))
    wait_contact(user_path, "phone", first, False)
    if os.environ.get("GITHUB_ACTIONS") == "true":
        # The disposable CI Compose override uses a 15-second lifetime.
        time.sleep(16)
        reject_code(verify_path, code, (400, 404, 412))
        print("Provider expired phone code rejected.")
    code = generated_code(phone_path + "/resend", {"returnCode": {}})
    call("POST", verify_path, {"verificationCode": code})
    wait_contact(user_path, "phone", first, True)
    reject_code(verify_path, code, (400, 404, 412))
    replacement_code = generated_code(phone_path, {"phone": second, "returnCode": {}})
    wait_contact(user_path, "phone", second, False)
    # An old code cannot verify the replacement. Account for the extremely
    # unlikely random equality without treating the new valid code as invalid.
    if code != replacement_code:
        reject_code(verify_path, code, (400, 404, 412))
    call("POST", verify_path, {"verificationCode": replacement_code})
    wait_contact(user_path, "phone", second, True)
    print("Provider phone verification passed: wrong code rejected, resend, valid code accepted, replay rejected and replacement verification reset.")


def verify_password_fixture():
    info, user_path = synthetic_fixture()
    wait_contact(user_path, "email", info["email"], True)
    password_path = user_path + "/password"
    code = call("POST", user_path + "/password_reset", {"returnCode": {}}).get("verificationCode")
    if not isinstance(code, str) or not code or len(code) > 20:
        raise ProvisionError("missing synthetic recovery code")
    new_password = "Ha1!" + secrets.token_hex(24)

    def reject(payload, statuses=(400, 401, 403, 404, 412)):
        try:
            call("POST", password_path, payload)
        except ProviderHTTPError as exc:
            if exc.status in statuses:
                return
            raise
        raise ProvisionError("provider accepted invalid or replayed password proof")

    payload = {"newPassword": {"password": new_password, "changeRequired": False}, "verificationCode": wrong_code(code)}
    reject(payload)
    payload["verificationCode"] = code
    call("POST", password_path, payload)
    reject({"newPassword": {"password": "Ha1!" + secrets.token_hex(24), "changeRequired": False}, "verificationCode": code})

    next_password = "Ha1!" + secrets.token_hex(24)
    change = {"newPassword": {"password": next_password, "changeRequired": False}, "currentPassword": info["password"]}
    reject(change)
    change["currentPassword"] = new_password
    call("POST", password_path, change)
    info["password"] = next_password
    write_secret("zitadel-test-credentials.json", json.dumps(info))
    print("Provider password recovery and change passed: wrong proof and replay rejected, reset and current-password change accepted.")


def fixture_session(info, checks):
    # Login service credential is the same isolated credential used by the
    # existing Go OIDC tests. The provisioning credential is not a login factor.
    payload = {"checks": {"user": {"userId": info["user_id"]}, **checks}, "lifetime": "60s"}
    return call("POST", "/v2/sessions", payload, "zitadel-test-login.pat")


def delete_fixture_session(session):
    session_id = session.get("sessionId", "")
    if not re.fullmatch(r"[A-Za-z0-9_-]{1,200}", session_id):
        raise ProvisionError("invalid synthetic session id")
    call("DELETE", "/v2/sessions/" + session_id, None, "zitadel-test-login.pat")


def verify_mfa_fixture():
    info, user_path = synthetic_fixture()
    wait_contact(user_path, "email", info["email"], True)
    path = user_path + "/totp"
    registration = call("POST", path, {})
    secret = registration.get("secret", "")
    if not re.fullmatch(r"[A-Z2-7]{16,128}", secret):
        raise ProvisionError("missing synthetic authenticator secret")

    def code():
        # Test-only RFC 6238 authenticator for the disposable fixture. Never
        # persist the secret or use this implementation in application runtime.
        key = base64.b32decode(secret + "=" * ((-len(secret)) % 8))
        digest = hmac.new(key, int(time.time() // 30).to_bytes(8, "big"), hashlib.sha1).digest()
        offset = digest[-1] & 15
        return str((int.from_bytes(digest[offset:offset + 4], "big") & 0x7fffffff) % 1000000).zfill(6)

    def rejected(callable_test):
        try:
            callable_test()
        except ProviderHTTPError as exc:
            if exc.status in (400, 401, 403, 412):
                return
            raise
        raise ProvisionError("provider accepted incorrect synthetic authentication proof")

    try:
        # Avoid a time-boundary race in the two short verification checks.
        if time.time() % 30 > 25:
            time.sleep(6)
        valid = code()
        rejected(lambda: call("POST", path + "/verify", {"code": wrong_code(valid)}))
        call("POST", path + "/verify", {"code": valid})
        password = {"password": {"password": info["password"]}}
        rejected(lambda: fixture_session(info, {"password": {"password": "incorrect-" + secrets.token_hex(12)}}))
        # Wait for a fresh TOTP step after enrollment; do not depend on
        # acceptance of the same TOTP twice.
        time.sleep(31)
        valid = code()
        rejected(lambda: fixture_session(info, {**password, "totp": {"code": wrong_code(valid)}}))
        session = fixture_session(info, {**password, "totp": {"code": valid}})
        delete_fixture_session(session)
        print("Provider TOTP enrollment and authentication passed; incorrect password and authenticator code rejected.")
    finally:
        call("DELETE", path)


def cleanup():
    path = SECRET / "zitadel-test-credentials.json"
    if not path.exists():
        return
    info = json.loads(read_secret(path.name))
    uid = str(uuid.UUID(info["user_id"]))
    if not re.fullmatch(r"healthos-e2e-[a-f0-9]{32}@example\.invalid", info.get("email", "")):
        raise ProvisionError("refusing non-synthetic identity cleanup")
    user = call("GET", "/v2/users/" + uid).get("user", {})
    if user.get("human", {}).get("email", {}).get("email") != info["email"]:
        raise ProvisionError("refusing cleanup of unverified synthetic fixture")
    call("DELETE", "/v2/users/" + uid)
    path.unlink()
    print("Removed synthetic provider fixture.")


if __name__ == "__main__":
    try:
        if not SECRET.is_dir() or SECRET.is_symlink():
            raise ProvisionError("local secret directory unavailable")
        commands = {"application": application, "fixture": fixture, "verify-fixture": verify_fixture, "verify-phone-fixture": verify_phone_fixture, "verify-password-fixture": verify_password_fixture, "verify-mfa-fixture": verify_mfa_fixture, "cleanup": cleanup}
        if len(sys.argv) != 2 or sys.argv[1] not in commands:
            raise ProvisionError("expected a supported development provisioning or synthetic verification command")
        commands[sys.argv[1]]()
    except (ProvisionError, OSError, KeyError, ValueError) as exc:
        # Never print raw HTTP responses, secret-bearing config or tracebacks.
        print(str(exc) if isinstance(exc, ProvisionError) else "local provisioning failed", file=sys.stderr)
        sys.exit(1)
