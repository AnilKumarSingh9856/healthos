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
import stat
import zlib
import uuid

import yaml
from openapi_schema_validator import OAS30Validator
from openapi_spec_validator import validate

if not __debug__ or not os.environ.get("COMPOSE_PROJECT_NAME", "").startswith("hosjwt"):
    raise SystemExit("Use the isolated auth-verify.sh fixture with Python assertions enabled")

spec = yaml.safe_load((Path(__file__).resolve().parents[1] / "contracts/openapi/auth.yaml").read_text())
validate(spec)
identity_spec = yaml.safe_load((Path(__file__).resolve().parents[1] / "contracts/openapi/identity.yaml").read_text())
validate(identity_spec)
for operation in spec["paths"].values():
    if "post" in operation:
        properties = operation["post"]["requestBody"]["content"]["application/json"]["schema"]["properties"]
        for field in ("password", "token"):
            if field in properties:
                assert properties[field]["writeOnly"] is True
port = int(subprocess.check_output(["docker", "compose", "port", "api", "8080"]).split(b":")[-1])
register, login, me = "/api/v1/auth/register", "/api/v1/auth/login", "/api/v1/me"
profile = "/api/v1/me/profile"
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


def call(path, expected, data=None, bearer=None, method=None, extra_headers=None):
    conn = HTTPConnection("127.0.0.1", port, timeout=10)
    method = method or ("GET" if path in (me, profile) else "POST")
    headers = {"Content-Type": "application/json"}
    if bearer:
        headers["Authorization"] = bearer
    if extra_headers:
        headers.update(extra_headers)
    conn.request(method, path, json.dumps(data) if data else None, headers)
    response = conn.getresponse()
    raw = response.read()
    conn.close()
    assert response.status in (expected if isinstance(expected, tuple) else (expected,)), (path, response.status, expected)
    assert response.headers["Cache-Control"] == "no-store"
    assert password.encode() not in raw and b"password_hash" not in raw
    contract_path = path.split("?", 1)[0]
    contract = identity_spec if contract_path == profile else spec
    schema = contract["paths"][contract_path][method.lower()]["responses"][str(response.status)]["content"]["application/json"]["schema"]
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
forgot = "/api/v1/auth/forgot-password"
reset = "/api/v1/auth/reset-password"
mailbox = Path(".secrets/mailbox")
assert stat.S_IMODE(mailbox.stat().st_mode) == 0o700
address = {"email": email}


def assert_expiry(table):
    stem = sql(f"SELECT id::text || '.' || (extract(epoch FROM expires_at)*1000000)::bigint FROM auth.{table} ORDER BY created_at DESC LIMIT 1")
    assert (mailbox / f"{stem}.{zlib.crc32(stem.encode()):08x}.txt").is_file()


def messages(recipient):
    links = []
    for message in mailbox.glob("*.txt"):
        lines = message.read_text().splitlines()
        if lines[0] == "To: " + recipient.lower() and len(lines) == 2:
            link = lines[1]
            assert link.startswith("http://127.0.0.1:18080/verify-email#")
            links.append(link.split("#")[1])
    return links


def recovery_messages(recipient):
    links = []
    for message in mailbox.glob("*.txt"):
        lines = message.read_text().splitlines()
        if lines[0] == "To: " + recipient.lower() and lines[1] == "Purpose: Password recovery":
            assert stat.S_IMODE(message.stat().st_mode) == 0o600
            link = lines[-1]
            assert link.startswith("http://127.0.0.1:18080/reset-password#")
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
assert_expiry("email_registrations")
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
    assert sql("SELECT count(*)=2 AND bool_and(password_hash='$argon2id$v=19$legacy') FROM auth.credentials") == "t"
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
assert call(profile, 401, bearer="Bearer malformed")["error_code"] == "unauthenticated"
initial_profile = call(profile, 200, bearer=auth)["data"]
assert initial_profile == {"display_name": None, "version": 1}
updated_profile = call(profile, 200, {"display_name": "  Synthetic Profile  ", "version": 1},
                       bearer=auth, method="PATCH")["data"]
assert updated_profile == {"display_name": "Synthetic Profile", "version": 2}
assert call(profile, 409, {"display_name": "Stale", "version": 1},
            bearer=auth, method="PATCH")["error_code"] == "conflict"
assert call(profile, 400, {"display_name": "", "version": 2},
            bearer=auth, method="PATCH")["error_code"] == "invalid_request"
assert call(profile, 200, {"display_name": None, "version": 2},
            bearer=auth, method="PATCH")["data"] == {"display_name": None, "version": 3}
assert call(me, 200, bearer=auth)["data"]["email"] == email.lower()
assert sql("SELECT profile_version=3 AND (SELECT credential_version=1 FROM auth.credentials WHERE email_normalized='synthetic@example.test') FROM identity.users WHERE id=(SELECT user_id FROM auth.credentials WHERE email_normalized='synthetic@example.test')") == "t"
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

# Forgot responses are generic across unknown addresses, eligible accounts,
# quota suppression, and local delivery failure.
unknown_recovery = call(forgot, 202, {"email": "missing-recovery@example.test"})
user_id = sql("SELECT user_id FROM auth.credentials WHERE email_normalized='synthetic@example.test'")
sql_fails(
    "INSERT INTO auth.password_recovery_challenges(id,user_id,token_hash,expires_at) "
    "VALUES(gen_random_uuid(),'" + user_id + "',decode(repeat('00',31),'hex'),now()+interval '30 minutes')",
    "password_recovery_challenges_token_hash_check",
)
sql_fails(
    "INSERT INTO auth.password_recovery_challenges(id,user_id,token_hash,expires_at) "
    "VALUES(gen_random_uuid(),'" + user_id + "',decode(repeat('00',32),'hex'),now()-interval '1 second')",
    "password_recovery_challenges_check",
)
sql_fails(
    "INSERT INTO auth.password_recovery_ip_buckets(endpoint,peer_ip,tokens,last_refill_at,last_seen_at) "
    "VALUES('forgot','192.0.2.1',31,now(),now())",
    "password_recovery_ip_buckets_tokens_check",
)
for state in ("suspended", "closed"):
    sql(f"UPDATE identity.users SET status='{state}' WHERE id='{user_id}'")
    assert call(forgot, 202, address) == unknown_recovery
    sql("UPDATE identity.users SET status='active' WHERE id='" + user_id + "'")
    assert sql("SELECT count(*) FROM auth.password_recovery_challenges c JOIN auth.credentials a USING(user_id) WHERE a.email_normalized='synthetic@example.test'") == "0"
sql("UPDATE auth.credentials SET email_verified_at=NULL WHERE user_id='" + user_id + "'")
assert call(forgot, 202, address) == unknown_recovery
sql("UPDATE auth.credentials SET email_verified_at=now() WHERE user_id='" + user_id + "'")
assert sql("SELECT count(*) FROM auth.password_recovery_challenges c JOIN auth.credentials a USING(user_id) WHERE a.email_normalized='synthetic@example.test'") == "0"
mailbox.chmod(0o500)
try:
    delivery_failure = call(forgot, 202, address)
finally:
    mailbox.chmod(0o700)
assert delivery_failure == unknown_recovery
assert not recovery_messages(email)
assert sql("SELECT count(*) FROM auth.password_recovery_challenges c JOIN auth.credentials a USING(user_id) WHERE a.email_normalized='synthetic@example.test'") == "1"
existing_hash = sql("SELECT encode(token_hash,'hex') FROM auth.password_recovery_challenges WHERE user_id='" + user_id + "' LIMIT 1")
sql_fails(
    "INSERT INTO auth.password_recovery_challenges(id,user_id,token_hash,expires_at) "
    "VALUES(gen_random_uuid(),'" + user_id + "',decode('" + existing_hash + "','hex'),now()+interval '30 minutes')",
    "duplicate key value",
)
def age_recovery_challenges():
    sql(f"UPDATE auth.password_recovery_challenges SET created_at=created_at-interval '61 seconds' WHERE user_id='{user_id}'")

age_recovery_challenges()
with ThreadPoolExecutor(2) as workers:
    concurrent_forgot = list(workers.map(lambda _: call(forgot, 202, address), range(2)))
assert concurrent_forgot == [unknown_recovery, unknown_recovery]
recovery_token, = recovery_messages(email)
assert_expiry("password_recovery_challenges")
assert sql("SELECT count(*) FROM auth.password_recovery_challenges c JOIN auth.credentials a USING(user_id) WHERE a.email_normalized='synthetic@example.test'") == "2"
assert sql("SELECT encode(token_hash,'hex') FROM auth.password_recovery_challenges WHERE user_id='" + user_id + "' ORDER BY created_at DESC LIMIT 1") == hashlib.sha256(base64.urlsafe_b64decode(recovery_token + "=")).hexdigest()
assert sql("SELECT expires_at-created_at BETWEEN interval '29 minutes 59 seconds' AND interval '30 minutes 1 second' FROM auth.password_recovery_challenges WHERE user_id='" + user_id + "' ORDER BY created_at DESC LIMIT 1") == "t"
assert call(forgot, 202, address) == unknown_recovery
assert len(recovery_messages(email)) == 1
age_recovery_challenges()
call(forgot, 202, address)
recovery_tokens = recovery_messages(email)
assert len(recovery_tokens) == 2
age_recovery_challenges()
call(forgot, 202, address)
recovery_tokens = recovery_messages(email)
assert len(recovery_tokens) == 3

conn = HTTPConnection("127.0.0.1", port, timeout=5)
conn.request("GET", "/reset-password")
recovery_page = conn.getresponse()
page_body = recovery_page.read()
assert recovery_page.headers["Cache-Control"] == "no-store"
assert "default-src 'none'" in recovery_page.headers["Content-Security-Policy"]
assert "script-src 'nonce-" in recovery_page.headers["Content-Security-Policy"]
assert recovery_page.status == 200 and recovery_page.headers["Referrer-Policy"] == "no-referrer"
assert recovery_page.headers["X-Frame-Options"] == "DENY" and recovery_page.headers["X-Content-Type-Options"] == "nosniff"
assert all(secret.encode() not in page_body for secret in recovery_tokens)
assert sql(f"SELECT count(*)=4 AND bool_and(consumed_at IS NULL) FROM auth.password_recovery_challenges WHERE user_id='{user_id}'") == "t"
conn.close()

recovery_password = "new synthetic recovery password"
bad_password = call(reset, 400, {"token": recovery_tokens[1], "password": "short"})
assert bad_password["error_code"] == "invalid_request"
invalid_recovery = call(reset, 400, {"token": "invalid", "password": recovery_password})
assert invalid_recovery["error_code"] == "invalid_recovery"
assert call(verify, 400, {"token": recovery_tokens[0], "password": recovery_password})["error_code"] == "invalid_verification"
assert call(reset, 400, {"token": secret, "password": recovery_password}) == invalid_recovery
expired_digest = hashlib.sha256(base64.urlsafe_b64decode(recovery_tokens[0] + "=")).hexdigest()
sql("UPDATE auth.password_recovery_challenges SET created_at=now()-interval '2 seconds',expires_at=now()-interval '1 second' WHERE token_hash=decode('" + expired_digest + "','hex')")
assert call(reset, 400, {"token": recovery_tokens[0], "password": recovery_password}) == invalid_recovery
sql("REVOKE UPDATE (password_hash) ON auth.credentials FROM auth_app")
assert call(reset, 503, {"token": recovery_tokens[1], "password": recovery_password})["error_code"] == "dependency_unavailable"
assert sql("SELECT credential_version=2 AND email_verified_at IS NOT NULL FROM auth.credentials WHERE user_id='" + user_id + "'") == "t"
assert sql("SELECT consumed_at IS NULL FROM auth.password_recovery_challenges WHERE token_hash=decode('" + hashlib.sha256(base64.urlsafe_b64decode(recovery_tokens[1] + "=")).hexdigest() + "','hex')") == "t"
sql("GRANT UPDATE (password_hash) ON auth.credentials TO auth_app")
# Advance elapsed time between independent cases, never between contenders.
sql("UPDATE auth.password_recovery_ip_buckets SET last_refill_at=now()-interval '1 minute' WHERE endpoint='reset'")
with ThreadPoolExecutor(2) as workers:
    resets = list(workers.map(
        lambda _: call(reset, (200, 400), {"token": recovery_tokens[1], "password": recovery_password}),
        range(2),
    ))
assert sum(result["success"] for result in resets) == 1
assert invalid_recovery in resets
assert sql("SELECT credential_version=3 AND email_verified_at IS NOT NULL FROM auth.credentials WHERE user_id='" + user_id + "'") == "t"
assert sql("SELECT count(*)=4 AND bool_and(consumed_at IS NOT NULL) FROM auth.password_recovery_challenges WHERE user_id='" + user_id + "'") == "t"
assert call(reset, 400, {"token": recovery_tokens[2], "password": recovery_password}) == invalid_recovery
call(me, 401, bearer=auth)
assert call(login, 401, account) == wrong
auth = "Bearer " + call(login, 200, dict(account, password=recovery_password))["data"]["access_token"]
assert call(me, 200, bearer=auth)["data"]["email"] == email.lower()
claims = json.loads(base64.urlsafe_b64decode(auth.split()[1].split(".")[1] + "=="))
assert type(claims["credential_version"]) is int and claims["credential_version"] == 3
age_recovery_challenges()
previous_recovery_tokens = set(recovery_tokens)
call(forgot, 202, address)
recovery_tokens = recovery_messages(email)
assert len(recovery_tokens) == 4, (
    len(recovery_tokens),
    sql("SELECT count(*) FROM auth.password_recovery_challenges WHERE user_id='" + user_id + "'"),
    sql("SELECT count(*) FROM auth.password_recovery_challenges WHERE user_id='" + user_id + "' AND created_at>now()-interval '1 hour'"),
    sql("SELECT count(*) FROM auth.password_recovery_challenges WHERE user_id='" + user_id + "' AND created_at>now()-interval '60 seconds'"),
)
new_recovery_tokens = set(recovery_tokens) - previous_recovery_tokens
assert len(new_recovery_tokens) == 1
overflow_token, = new_recovery_tokens
overflow_digest = hashlib.sha256(base64.urlsafe_b64decode(overflow_token + "=")).hexdigest()
overflow_hash = sql("SELECT password_hash FROM auth.credentials WHERE user_id='" + user_id + "'")
sql("UPDATE auth.credentials SET credential_version=9223372036854775807 WHERE user_id='" + user_id + "'")
overflow = call(reset, 500, {"token": overflow_token, "password": recovery_password})
assert overflow["error_code"] == "internal_error"
assert sql("SELECT credential_version=9223372036854775807 AND password_hash='" + overflow_hash + "' FROM auth.credentials WHERE user_id='" + user_id + "'") == "t"
assert sql("SELECT consumed_at IS NULL FROM auth.password_recovery_challenges WHERE token_hash=decode('" + overflow_digest + "','hex')") == "t"
sql("UPDATE auth.credentials SET credential_version=3 WHERE user_id='" + user_id + "'")
age_recovery_challenges()
call(forgot, 202, address)
assert len(recovery_messages(email)) == 4

# A valid password and previously issued bearer are insufficient without verification.
sql("UPDATE auth.credentials SET email_verified_at=NULL WHERE email_normalized='synthetic@example.test'")
assert call(login, 401, dict(account, password=recovery_password)) == wrong
call(me, 401, bearer=auth)
assert call(register, 202, address) == first and messages(email) == sent
sql("UPDATE auth.credentials SET email_verified_at=now() WHERE email_normalized='synthetic@example.test'")
for state in ("suspended", "closed", "pending"):
    sql(f"UPDATE identity.users SET status='{state}' WHERE id IN (SELECT user_id FROM auth.credentials WHERE email_verified_at IS NOT NULL)")
    assert call(login, 401, dict(account, password=recovery_password)) == wrong
    call(me, 401, bearer=auth)
    call(profile, 401, bearer=auth)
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
sql("UPDATE auth.password_recovery_challenges SET created_at=now()-interval '2 hours',expires_at=now()-interval '1 hour',consumed_at=now()-interval '30 minutes' WHERE token_hash=decode('" + expired_digest + "','hex')")
sql("UPDATE auth.password_recovery_ip_buckets SET last_seen_at=now()-interval '10 minutes'")
stem = f"{uuid.uuid4()}.{int(time.time() - 7200) * 1000000}"
expired_message = mailbox / f"{stem}.{zlib.crc32(stem.encode()):08x}.txt"
legacy_message = mailbox / f"{uuid.uuid4()}.txt"
legacy_message.write_text("To: legacy@example.test\nhttp://127.0.0.1:18080/verify-email#legacy\n")
os.utime(legacy_message, (1, 1))
expired_message.write_text("To: synthetic@example.test\nPurpose: Password recovery\nhttp://127.0.0.1:18080/reset-password#maintenance-sentinel\n")
expired_message.chmod(0o600)
os.utime(expired_message, (time.time() - 7200, time.time() - 7200))
# A shorter verification TTL must preserve live mail with old mtimes.
# A longer recovery TTL must not retain already expired messages.
live_files = list(mailbox.glob("*.txt"))
for message in live_files:
    if message != expired_message:
        os.utime(message, (1, 1))
maintenance = subprocess.check_output([
    "docker", "compose", "run", "--rm", "--no-deps", "-e", "HEALTHOS_VERIFICATION_TTL=1m",
    "-e", "HEALTHOS_RECOVERY_TTL=24h", "--entrypoint", "/healthos-api", "api", "auth-maintenance",
], text=True)
assert "Auth maintenance completed" in maintenance and "maintenance-sentinel" not in maintenance
assert sql("SELECT count(*) FROM auth.password_recovery_challenges WHERE token_hash=decode('" + expired_digest + "','hex')") == "0"
assert sql("SELECT count(*) FROM auth.password_recovery_ip_buckets WHERE last_seen_at<now()-interval '5 minutes'") == "0"
assert not expired_message.exists() and all(m.exists() for m in live_files if m != expired_message)
call(forgot, 202, {"email": "ip-0@example.test"})
sql("UPDATE auth.password_recovery_ip_buckets SET last_refill_at=clock_timestamp()+interval '1 hour' WHERE endpoint='forgot'")
for i in range(1, 30):
    call(forgot, 202, {"email": f"ip-{i}@example.test"})
assert call(forgot, 429, {"email": "ip-blocked@example.test"})["error_code"] == "rate_limited"
assert call(reset, 400, {"token": "invalid", "password": recovery_password})["error_code"] == "invalid_recovery"
sql("UPDATE auth.password_recovery_ip_buckets SET last_refill_at=clock_timestamp()+interval '1 hour' WHERE endpoint='reset'")
for _ in range(4):
    assert call(reset, 400, {"token": "invalid", "password": recovery_password})["error_code"] == "invalid_recovery"
assert call(reset, 429, {"token": "invalid", "password": recovery_password})["error_code"] == "rate_limited"
sql("UPDATE auth.password_recovery_ip_buckets SET last_refill_at=clock_timestamp()+interval '1 hour' WHERE endpoint='reset'")
subprocess.run(["docker", "compose", "-f", "compose.yaml", "-f", "rotation.yaml", "up",
                "--force-recreate", "-d", "--wait", "api"], check=True, stdout=subprocess.DEVNULL)
port = int(subprocess.check_output(["docker", "compose", "port", "api", "8080"]).split(b":")[-1])
assert call(forgot, 429, {"email": "ip-after-restart@example.test"})["error_code"] == "rate_limited"
assert call(reset, 429, {"token": "invalid", "password": recovery_password})["error_code"] == "rate_limited"
check_logs(*messages(retry), *messages(rollback), *sent, *recovery_tokens, token, auth.split()[1])
sql("DELETE FROM auth.credentials WHERE email_normalized='synthetic@example.test'")
call(me, 401, bearer=auth)
# Allow natural refill by advancing elapsed database time after the restart probe.
sql("UPDATE auth.password_recovery_ip_buckets SET last_refill_at=now()-interval '2 minutes'")
old_bearer = "Bearer " + call(login, 200, dict(account, email=rollback))["data"]["access_token"]
state = ("SELECT status,email_verified_at,credential_version FROM identity.users u "
         "JOIN auth.credentials a ON a.user_id=u.id WHERE a.email_normalized='rollback@example.test'")
original = sql(state)
assert original.endswith("|1")
assert call(profile, 200, bearer=old_bearer)["data"] == {"display_name": None, "version": 1}
assert call(profile, 200, {"display_name": "Before reset", "version": 1},
            bearer=old_bearer, method="PATCH")["data"] == {"display_name": "Before reset", "version": 2}
assert call(forgot, 202, {"email": rollback}) == unknown_recovery
sql("UPDATE auth.password_recovery_challenges SET created_at=now()-interval '61 seconds' "
    "WHERE user_id=(SELECT user_id FROM auth.credentials WHERE email_normalized='rollback@example.test')")
assert call(forgot, 202, {"email": rollback}) == unknown_recovery
siblings = recovery_messages(rollback)
assert len(set(siblings)) == 2
sql("UPDATE identity.users SET status='suspended' WHERE id=(SELECT user_id FROM auth.credentials WHERE email_normalized='rollback@example.test')")
assert call(reset, 400, {"token": siblings[0], "password": password}) == invalid_recovery
assert sql(state) == original.replace("active", "suspended")
sql("UPDATE identity.users SET status='active' WHERE id=(SELECT user_id FROM auth.credentials WHERE email_normalized='rollback@example.test')")
choices = ["synthetic first replacement", "synthetic second replacement"]
with ThreadPoolExecutor(3) as workers:
    reset_futures = [workers.submit(call, reset, (200, 400), {
        "token": siblings[i], "password": choices[i],
    }) for i in range(2)]
    profile_future = workers.submit(
        call, profile, (200, 401), {"display_name": "During reset", "version": 2},
        old_bearer, "PATCH",
    )
    results = [future.result() for future in reset_futures]
    profile_race = profile_future.result()
assert results.count(invalid_recovery) == 1
winner = 1 - results.index(invalid_recovery)
assert results[winner]["success"] and results[winner]["data"] is None
assert sql(state) == original[:-1] + "2"
if profile_race["success"]:
    assert profile_race["data"] == {"display_name": "During reset", "version": 3}
else:
    assert profile_race["error_code"] == "unauthenticated"
for link in siblings:
    assert call(reset, 400, {"token": link, "password": password}) == invalid_recovery
call(me, 401, bearer=old_bearer)
for rejected in (password, choices[1 - winner]):
    assert call(login, 401, {"email": rollback, "password": rejected}) == wrong
winner_token = call(login, 200, {"email": rollback, "password": choices[winner]})["data"]["access_token"]
call(me, 200, bearer="Bearer " + winner_token)
expected_profile = {"display_name": "During reset", "version": 3} if profile_race["success"] else {
    "display_name": "Before reset", "version": 2,
}
assert call(profile, 200, bearer="Bearer " + winner_token)["data"] == expected_profile
check_logs("Before reset", "During reset", *siblings, *choices, old_bearer.split()[1], winner_token, rollback)

# Two synthetic users prove that the profile actor cannot be overridden by
# request fields, query parameters, or arbitrary headers.
second_id = "01930000-0000-7000-8000-000000000022"
second_email = "isolation@example.test"
sql(
    "INSERT INTO identity.users(id,public_id,status) VALUES('" + second_id + "','usr-0000000000000022','active'); "
    "INSERT INTO auth.credentials(user_id,email_normalized,password_hash,email_verified_at,credential_version) "
    "SELECT '" + second_id + "','" + second_email + "',password_hash,email_verified_at,credential_version "
    "FROM auth.credentials WHERE email_normalized='" + rollback + "'"
)
subprocess.run(["docker", "compose", "-f", "compose.yaml", "-f", "rotation.yaml", "up",
                "--force-recreate", "-d", "--wait", "api"],
               check=True, stdout=subprocess.DEVNULL)
port = int(subprocess.check_output(["docker", "compose", "port", "api", "8080"]).split(b":")[-1])
second_token = call(login, 200, {"email": second_email, "password": choices[winner]})["data"]["access_token"]
second_auth = "Bearer " + second_token
first_auth = "Bearer " + winner_token
first_id = sql("SELECT user_id FROM auth.credentials WHERE email_normalized='" + rollback + "'")
assert call(profile, 400, {"display_name": "Private Name A", "version": 1, "user_id": second_id},
            bearer=first_auth, method="PATCH")["error_code"] == "invalid_request"
assert call(profile + "?user_id=" + second_id, 200, bearer=first_auth, method="GET",
            extra_headers={"X-User-ID": second_id})["data"] == expected_profile
first_profile_version = expected_profile["version"]
assert call(profile, 200, {"display_name": "Private Name A", "version": first_profile_version},
            bearer=first_auth, method="PATCH")["data"] == {
                "display_name": "Private Name A", "version": first_profile_version + 1,
            }
assert call(profile, 200, bearer=second_auth)["data"] == {"display_name": None, "version": 1}
assert call(profile, 200, {"display_name": "Private Name B", "version": 1},
            bearer=second_auth, method="PATCH")["data"] == {"display_name": "Private Name B", "version": 2}
assert call(profile, 200, bearer=first_auth)["data"] == {
    "display_name": "Private Name A", "version": first_profile_version + 1,
}
assert sql(
    "SELECT (SELECT profile_version=" + str(first_profile_version + 1) + " FROM identity.users WHERE id='" + first_id + "') "
    "AND (SELECT profile_version=2 FROM identity.users WHERE id='" + second_id + "')"
) == "t"
assert sql(
    "SELECT bool_and(credential_version=2) FROM auth.credentials WHERE user_id IN ('" + first_id + "','" + second_id + "')"
) == "t"
call(me, 200, bearer=first_auth)
call(me, 200, bearer=second_auth)
check_logs("Private Name A", "Private Name B", second_email, second_token, winner_token)

subprocess.run(["docker", "compose", "stop", "postgres"], check=True, stdout=subprocess.DEVNULL)
call(me, 503, bearer=auth)
call(profile, 503, bearer=first_auth)
assert call(forgot, 503, address)["error_code"] == "dependency_unavailable"
assert call(reset, 503, {"token": "invalid", "password": password})["error_code"] == "dependency_unavailable"
print("Email-first activation, replay, race, rollback, limits, delivery, eligibility, rotation and contract checks passed.")
