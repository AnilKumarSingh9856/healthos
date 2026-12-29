"""Run only in the disposable Compose project created by auth-verify.sh."""
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection
from pathlib import Path
import json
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
    assert response.status == expected, (path, response.status, expected)
    assert response.headers["Cache-Control"] == "no-store"
    assert password.encode() not in raw and b"password_hash" not in raw
    schema = spec["paths"][path][method.lower()]["responses"][str(expected)]["content"]["application/json"]["schema"]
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


before = int(sql("SELECT count(*) FROM identity.users"))
with ThreadPoolExecutor(2) as workers:
    first, second = workers.map(lambda _: call(register, 200, account), range(2))
assert first == second == call(register, 200, dict(account, email=" synthetic@example.test ", password="alternate test password"))
assert int(sql("SELECT count(*) FROM identity.users")) == before + 1
assert sql("SELECT count(*) FROM auth.credentials WHERE email_normalized='synthetic@example.test' AND password_hash LIKE '$argon2id$%'") == "1"
assert sql("SELECT substr(user_id::text,15,1) FROM auth.credentials") == "7"
wrong = call(login, 401, dict(account, password="wrong"))
assert wrong == call(login, 401, dict(account, email="missing@example.test"))
token = call(login, 200, account)["data"]["access_token"]
auth = "Bearer " + token
assert call(me, 200, bearer=auth)["data"]["email"] == email.lower()
for header in (None, "Basic x", "Bearer malformed", auth + "x"):
    call(me, 401, bearer=header)
rotate(True)
call(me, 200, bearer=auth)
new_auth = "Bearer " + call(login, 200, account)["data"]["access_token"]
rotate(False)
call(me, 401, bearer=auth)
auth = new_auth
call(me, 200, bearer=auth)
for state in ("suspended", "closed", "pending"):
    sql(f"UPDATE identity.users SET status='{state}' WHERE id IN (SELECT user_id FROM auth.credentials)")
    assert call(login, 401, account) == wrong
    call(me, 401, bearer=auth)
call(register, 400, dict(account, password="short"))
call(register, 413, dict(account, password="p" * 5000))
# A failed credential insert must roll back the preceding identity insert.
sql("REVOKE INSERT (user_id,email_normalized,password_hash) ON auth.credentials FROM auth_app")
call(register, 503, dict(account, email="rollback@example.test"))
assert int(sql("SELECT count(*) FROM identity.users")) == before + 1
for _ in range(10):
    call(register, 400, {"email": "limit@example.test", "password": "short"})
call(register, 429, {"email": "LIMIT@example.test", "password": "short"})
logs = subprocess.check_output(["docker", "compose", "logs", "api"])
assert all(value.encode() not in logs for value in (token, password, email, email.lower(), "argon2id"))
print("Auth contract, registration race, rollback, login, eligibility, bearer, limits and log checks passed.")
