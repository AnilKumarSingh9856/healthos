"""Check the Build 00 OpenAPI document and the loopback API's wire responses."""
import argparse
import json
import time
from http.client import HTTPConnection
from pathlib import Path
from uuid import UUID

import yaml
from openapi_schema_validator import OAS30Validator
from openapi_spec_validator import validate


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def request(port, method, path, limit=4096):
    connection = HTTPConnection("127.0.0.1", port, timeout=5)
    try:
        connection.request(method, path, headers={"X-Request-ID": "untrusted"})
        response = connection.getresponse()
        return response.status, response.headers, response.read(limit)
    finally:
        connection.close()


def probe(port, method, path, expected):
    # Retry only startup and pool warmup. HTTPConnection never follows redirects.
    for attempt in range(15):
        try:
            status, headers, body = request(port, method, path)
        except ConnectionRefusedError:
            if attempt == 14:
                raise SystemExit(f"{method} {path} connection refused") from None
        else:
            if status == expected:
                return headers, body
            if status != 503 or expected != 200 or attempt == 14:
                raise SystemExit(f"{method} {path} returned {status}, expected {expected}")
        time.sleep(1)


def check_headers(headers, definitions, seen):
    request_id = headers.get("X-Request-ID", "")
    require(request_id not in seen and UUID(request_id).version == 4, "Invalid request ID")
    seen.add(request_id)
    require(headers.get("Content-Type") == "application/json", "Incorrect content type")
    for name, header in definitions.items():
        value = headers.get(name)
        require(value is not None, f"Missing {name}")
        if header["schema"]["type"] == "integer":
            value = int(value)
        require(OAS30Validator(header["schema"]).is_valid(value), f"Invalid {name}")


def verify(port, readiness):
    contract = Path(__file__).resolve().parents[1] / "contracts/openapi/health.yaml"
    spec = yaml.safe_load(contract.read_text(encoding="utf-8"))
    validate(spec)
    seen = set()
    errors = OAS30Validator(spec["components"]["schemas"]["RouterError"])
    for path, expected in (("/healthz", 200), ("/readyz", readiness)):
        operations = spec["paths"][path]
        get = operations["get"]["responses"][str(expected)]
        head = operations["head"]["responses"][str(expected)]
        headers, body = probe(port, "GET", path, expected)
        check_headers(headers, get["headers"], seen)
        require(len(body) == int(headers["Content-Length"]), f"GET {path} incorrect length")
        schema = get["content"]["application/json"]["schema"]
        require(OAS30Validator(schema).is_valid(json.loads(body)), f"GET {path} schema mismatch")

        headers, empty = probe(port, "HEAD", path, expected)
        check_headers(headers, head["headers"], seen)
        require(not empty and "content" not in head, f"HEAD {path} unexpected content")
        require(int(headers["Content-Length"]) == len(body), f"HEAD {path} length differs from GET")

        headers, body = probe(port, "POST", path, 405)
        check_headers(headers, get["headers"], seen)
        require(headers.get("Allow") == "GET, HEAD", f"POST {path} incorrect Allow")
        error = json.loads(body)
        require(errors.is_valid(error) and error["error_code"] == "method_not_allowed", "Invalid 405")

    headers, body = probe(port, "GET", "/__build00_missing", 404)
    check_headers(headers, spec["paths"]["/healthz"]["get"]["responses"]["200"]["headers"], seen)
    error = json.loads(body)
    require(errors.is_valid(error) and error["error_code"] == "not_found", "Invalid 404")
    print(f"Health OpenAPI and live GET, HEAD, 404, 405 checks passed (readiness {readiness}).")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=18080)
    parser.add_argument("--readiness", type=int, choices=(200, 503), required=True)
    args = parser.parse_args()
    verify(args.port, args.readiness)
