"""Run only in the disposable Compose project created by auth-verify.sh."""
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection
from pathlib import Path
import json
import base64
import hashlib
import time
import os
import subprocess
import secrets
import shutil

import yaml
from openapi_schema_validator import OAS30Validator
from openapi_spec_validator import validate

if not __debug__ or not os.environ.get("COMPOSE_PROJECT_NAME", "").startswith("hosjwt"):
    raise SystemExit("Use the isolated auth-verify.sh fixture with Python assertions enabled")

spec = yaml.safe_load((Path(__file__).resolve().parents[1] / "contracts/openapi/auth.yaml").read_text())
validate(spec)
port = int(subprocess.check_output(["docker", "compose", "port", "api", "8080"]).split(b":")[-1])
register, login, me = "/api/v1/auth/register", "/api/v1/auth/login", "/api/v1/me"
email = "Synthetic@Example.test"
password = "synthetic test password"
account = {"email": email, "password": password}


def sql(statement):
    return subprocess.check_output([
        "docker", "compose", "exec", "-T", "postgres", "psql", "-X", "-U", "postgres",
        "-d", "healthos_control", "-qAt", "-v", "ON_ERROR_STOP=1", "-c", statement,
    ], text=True).strip()


def sql_fails(statement, expected):
    result = subprocess.run([
        "docker", "compose", "exec", "-T", "postgres", "psql", "-X", "-U", "postgres",
        "-d", "healthos_control", "-qAt", "-v", "ON_ERROR_STOP=1", "-c", statement,
    ], text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    assert result.returncode != 0 and expected in result.stdout, result.stdout


def call(path, expected, data=None, bearer=None):
    conn = HTTPConnection("127.0.0.1", port, timeout=10)
    method = "GET" if path == me else "POST"
    headers = {"Content-Type": "application/json"}
    if bearer:
        headers["Authorization"] = bearer
    conn.request(method, path, json.dumps(data) if data else None, headers)
    response = conn.getresponse()
    raw = response.read()
    conn.close()
    assert response.status in (expected if isinstance(expected, tuple) else (expected,)), (path, response.status, expected)
    assert response.headers["Cache-Control"] == "no-store"
    assert password.encode() not in raw and b"password_hash" not in raw
    schema = spec["paths"][path][method.lower()]["responses"][str(response.status)]["content"]["application/json"]["schema"]
    result = json.loads(raw)
    assert OAS30Validator(schema).is_valid(result), (path, expected, "schema")
    return result


def rotate(previous):
    global port
    keys = Path(".secrets")
    active = keys / "jwt_key"
    overlay = Path("rotation.yaml")
    config = {"environment": {"HEALTHOS_JWT_KID": "dev2"}}
    if previous:
        shutil.copy(active, keys / "jwt_previous")
        active.write_text(secrets.token_hex(32))
        config["environment"]["HEALTHOS_JWT_PREVIOUS_KID"] = "dev1"
        config["volumes"] = ["./.secrets/jwt_previous:/run/secrets/jwt_previous:ro"]
    overlay.write_text(yaml.safe_dump({"services": {"api": config}}))
    subprocess.run(["docker", "compose", "-f", "compose.yaml", "-f", str(overlay),
                    "up", "--force-recreate", "-d", "--wait", "api"], check=True)
    port = int(subprocess.check_output(["docker", "compose", "port", "api", "8080"]).split(b":")[-1])


verify = "/api/v1/auth/verify-email"
mailbox = Path(".secrets/mailbox")
address = {"email": email}


def messages(recipient):
    links = []
    for message in mailbox.glob("*.txt"):
        to, link = message.read_text().splitlines()
        if to == "To: " + recipient.lower():
            assert link.startswith("http://127.0.0.1:18080/verify-email#")
            links.append(link.split("#")[1])
    return links


def check_logs(*private):
    logs = subprocess.check_output(["docker", "compose", "logs", "api"])
    assert all(value.encode() not in logs for value in (*private, password, email, email.lower(), "argon2id"))
    return logs


def advance(recipient):
    sql(f"UPDATE auth.email_registrations SET created_at=created_at-interval '61 seconds' WHERE email_normalized='{recipient.lower()}'")


def interrupt_activation(data):
    # Hold only the credential write. A disconnected client must leave
    # both the account count and the outstanding verification link intact.
    cmd = ["docker", "compose", "exec", "-T", "postgres", "psql", "-X", "-U", "postgres",
           "-d", "healthos_control", "-qAt", "-v", "ON_ERROR_STOP=1"]
    conn = HTTPConnection("127.0.0.1", port, timeout=10)
    with subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True) as lock:
        lock.stdin.write("BEGIN; LOCK TABLE auth.credentials IN SHARE MODE; SELECT 1;\n")
        lock.stdin.flush()
        assert lock.stdout.readline().strip() == "1"
        try:
            conn.request("POST", verify, json.dumps(data), {"Content-Type": "application/json"})
            waiting = "SELECT count(*) FROM pg_locks WHERE relation='auth.credentials'::regclass AND NOT granted"
            until = time.monotonic() + 4
            while sql(waiting) == "0":
                assert time.monotonic() < until, "registration never reached insert"
            conn.close()
            time.sleep(0.5)
        finally:
            conn.close()
            lock.communicate("ROLLBACK;\n")
    time.sleep(0.3)
    assert sql("SELECT count(*) FROM pg_stat_activity WHERE usename='auth_app' AND xact_start IS NOT NULL") == "0"


def counts():
    return sql("SELECT (SELECT count(*) FROM identity.users),(SELECT count(*) FROM auth.credentials)")


before = int(sql("SELECT count(*) FROM identity.users"))
initial = counts()
with ThreadPoolExecutor(2) as workers:
    first, second = workers.map(lambda _: call(register, 202, address), range(2))
assert first == second == call(register, 202, {"email": " synthetic@example.test "})
assert counts() == initial
call(register, 400, account)
call(register, 413, {"email": "p" * 5000})
call(login, 401, account)
secret, = messages(email)
digest = hashlib.sha256(base64.urlsafe_b64decode(secret + "=")).hexdigest()
assert sql("SELECT encode(token_hash,'hex') FROM auth.email_registrations") == digest
assert sql("SELECT expires_at-created_at=interval '30 minutes' FROM auth.email_registrations") == "t"
conn = HTTPConnection("127.0.0.1", port, timeout=5)
conn.request("GET", "/verify-email")
page = conn.getresponse()
assert page.status == 200 and page.headers["Referrer-Policy"] == "no-referrer"
assert secret.encode() not in page.read()
conn.close()
assert counts() == initial

if before:
    assert sql("SELECT email_verified_at IS NULL FROM auth.credentials WHERE email_normalized='legacy@example.test'") == "t"
    assert sql("SELECT credential_version=1 FROM auth.credentials WHERE email_normalized='legacy@example.test'") == "t"
    assert sql("SELECT email_verified_at IS NOT NULL AND credential_version=1 FROM auth.credentials WHERE email_normalized='verified-legacy@example.test'") == "t"
    sql_fails(
        "UPDATE auth.credentials SET credential_version=0 WHERE email_normalized='legacy@example.test'",
        "credentials_credential_version_positive",
    )
    call(login, 401, dict(account, email="legacy@example.test"))
    call(login, 401, dict(account, email="verified-legacy@example.test"))
    assert call(register, 202, {"email": "legacy@example.test"}) == first
    assert not messages("legacy@example.test")

chosen = {"token": secret, "password": password}
call(verify, 400, dict(chosen, password="short"))
call(verify, 400, dict(chosen, password="é" * 513))
invalid = call(verify, 400, dict(chosen, token="invalid"))
assert invalid["error_code"] == "invalid_verification"
advance(email)
call(register, 202, address)
sibling, = set(messages(email)) - {secret}
advance(email)
with ThreadPoolExecutor(3) as workers:
    activations = [workers.submit(call, verify, (201, 400), chosen) for _ in range(2)]
    resend = workers.submit(call, register, 202, address)
    results = [f.result() for f in activations]
    assert resend.result() == first
assert sum(r["success"] for r in results) == 1
assert invalid in results
assert call(verify, 400, chosen) == call(verify, 400, dict(chosen, token=sibling)) == invalid
assert int(sql("SELECT count(*) FROM identity.users")) == before + 1
assert sql("SELECT count(*) FROM auth.email_registrations") == "0"
assert sql("SELECT credential_version=1 FROM auth.credentials WHERE email_normalized='synthetic@example.test'") == "t"
assert sql("SELECT substr(user_id::text,15,1) FROM auth.credentials WHERE email_normalized='synthetic@example.test' AND email_verified_at IS NOT NULL") == "7"
sent = messages(email)
assert call(register, 202, address) == first and messages(email) == sent
wrong = call(login, 401, dict(account, password="wrong"))
assert wrong == call(login, 401, dict(account, email="missing@example.test"))
token = call(login, 200, account)["data"]["access_token"]
claims = json.loads(base64.urlsafe_b64decode(token.split(".")[1] + "=="))
assert type(claims["credential_version"]) is int and claims["credential_version"] == 1
auth = "Bearer " + token
assert call(me, 200, bearer=auth)["data"]["email"] == email.lower()
sql_fails(
    "UPDATE auth.credentials SET credential_version=0 WHERE email_normalized='synthetic@example.test'",
    "credentials_credential_version_positive",
)
for header in (None, "Basic x", "Bearer malformed", auth + "x"):
    call(me, 401, bearer=header)
check_logs(*sent, token)
rotate(True)
call(me, 200, bearer=auth)
new_auth = "Bearer " + call(login, 200, account)["data"]["access_token"]
rotate(False)
call(me, 401, bearer=auth)
auth = new_auth
call(me, 200, bearer=auth)
sql("UPDATE auth.credentials SET credential_version=credential_version+1 WHERE email_normalized='synthetic@example.test'")
call(me, 401, bearer=auth)
auth = "Bearer " + call(login, 200, account)["data"]["access_token"]
claims = json.loads(base64.urlsafe_b64decode(auth.split()[1].split(".")[1] + "=="))
assert type(claims["credential_version"]) is int and claims["credential_version"] == 2
call(me, 200, bearer=auth)
# A valid password and previously issued bearer are insufficient without verification.
sql("UPDATE auth.credentials SET email_verified_at=NULL WHERE email_normalized='synthetic@example.test'")
assert call(login, 401, account) == wrong
call(me, 401, bearer=auth)
assert call(register, 202, address) == first and messages(email) == sent
sql("UPDATE auth.credentials SET email_verified_at=now() WHERE email_normalized='synthetic@example.test'")
for state in ("suspended", "closed", "pending"):
    sql(f"UPDATE identity.users SET status='{state}' WHERE id IN (SELECT user_id FROM auth.credentials WHERE email_verified_at IS NOT NULL)")
    assert call(login, 401, account) == wrong
    call(me, 401, bearer=auth)
    assert call(register, 202, address) == first and messages(email) == sent

retry = "retry@example.test"
mailbox.chmod(0o500)
try:
    assert call(register, 202, {"email": retry}) == first
finally:
    mailbox.chmod(0o700)
assert not messages(retry) and b"delivery_failure" in check_logs(*sent)
for _ in range(5):
    advance(retry)
    call(register, 202, {"email": retry})
assert len(messages(retry)) == 4  # first failed reservation also counted
expired = messages(retry)[0]
sql("UPDATE auth.email_registrations SET expires_at=now()-interval '1 second' WHERE email_normalized='retry@example.test'")
assert call(verify, 400, dict(chosen, token=expired)) == invalid
sql("UPDATE auth.email_registrations SET created_at=created_at-interval '25 hours'")
rollback = "rollback@example.test"
call(register, 202, {"email": rollback})
assert sql("SELECT count(*) FROM auth.email_registrations") == "1"
assert call(verify, 400, dict(chosen, token=expired)) == invalid
pending = dict(chosen, token=messages(rollback)[0])
old_counts = counts()
interrupt_activation(pending)
assert counts() == old_counts
sql("REVOKE INSERT (user_id,email_normalized,password_hash,email_verified_at) ON auth.credentials FROM auth_app")
call(verify, 503, pending)
assert counts() == old_counts
sql("GRANT INSERT (user_id,email_normalized,password_hash,email_verified_at) ON auth.credentials TO auth_app")
call(verify, 201, pending)
check_logs(*messages(retry), *messages(rollback), *sent, token, auth.split()[1])
sql("DELETE FROM auth.credentials WHERE email_normalized='synthetic@example.test'")
call(me, 401, bearer=auth)
subprocess.run(["docker", "compose", "stop", "postgres"], check=True, stdout=subprocess.DEVNULL)
call(me, 503, bearer=auth)
print("Email-first activation, replay, race, rollback, limits, delivery, eligibility, rotation and contract checks passed.")
