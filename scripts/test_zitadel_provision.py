"""Local OIDC registration and diagnostic regression tests. No network access."""
import importlib.util
import io
import json
import pathlib
import unittest
from unittest.mock import Mock, patch

spec = importlib.util.spec_from_file_location("provision", pathlib.Path(__file__).with_name("zitadel-provision.py"))
provision = importlib.util.module_from_spec(spec)
spec.loader.exec_module(provision)


class ProvisionTests(unittest.TestCase):
    def setUp(self):
        self.config = {
            "clientId": "test-client",
            "redirectUris": ["http://localhost:18080/api/v1/auth/callback"],
            "responseTypes": ["OIDC_RESPONSE_TYPE_CODE"],
            "grantTypes": ["OIDC_GRANT_TYPE_AUTHORIZATION_CODE"],
            "appType": "OIDC_APP_TYPE_USER_AGENT",
            "authMethodType": "OIDC_AUTH_METHOD_TYPE_NONE",
            "devMode": True,
            "loginVersion": {"loginV2": {}},
            "backChannelLogoutUri": "http://198.51.100.2:8080/api/v1/auth/backchannel-logout",
        }
        self.project = {"id": "123"}
        self.active = {"state": "APP_STATE_ACTIVE", "oidcConfig": self.config}
        self.resources = {}
        self.call = Mock(side_effect=self.provider)
        self.write = Mock()
        for target, value in (("call", self.call), ("write_secret", self.write), ("print", Mock())):
            patcher = patch.object(provision, target, value, create=True)
            patcher.start()
            self.addCleanup(patcher.stop)

    def provider(self, method, path, body=None):
        if (method, path) == ("GET", "/management/v1/orgs/me"):
            return {"org": {"name": "HealthOS Development"}}
        if (method, path) == ("GET", "/management/v1/policies/login"):
            return {"policy": {"allowRegister": True}}
        self.assertEqual(method, "POST")
        if path.endswith("/_search"):
            return {"result": self.resources.get(path, [])}
        if path == "/management/v1/projects":
            self.resources[path + "/_search"] = [dict(self.project, name=body["name"])]
            return self.project
        self.assertEqual(path, "/management/v1/projects/123/apps/oidc")
        self.assertEqual(body, {"name": "HealthOS Web PKCE", **{k: v for k, v in self.config.items() if k != "clientId"}})
        self.resources["/management/v1/projects/123/apps/_search"] = [dict(self.active, name=body["name"])]
        return {"clientId": self.config["clientId"]}

    def test_create_and_repeat_without_mutation(self):
        provision.application()
        provision.application()
        creates = [c for c in self.call.call_args_list if c.args[0] == "POST" and not c.args[1].endswith("/_search")]
        self.assertEqual(len(creates), 2)
        self.assertEqual(self.write.call_count, 2)
        self.write.assert_called_with("zitadel-client-id", "test-client")

    def test_reject_drift_without_overwriting(self):
        provision.application()
        self.write.reset_mock()
        self.config["backChannelLogoutUri"] = "http://api:8080/api/v1/auth/backchannel-logout"
        with self.assertRaisesRegex(provision.ProvisionError, "backChannelLogoutUri"):
            provision.application()
        self.write.assert_not_called()

    def test_only_known_diagnostic_is_exposed(self):
        raw = json.dumps({"message": "private", "details": [{"id": "PROJECT-msNebo", "message": "private"}]})
        diagnostic = provision.provider_diagnostic(io.BytesIO(raw.encode()))
        message = b'{"message":"private (PROJECT-msNebo)"}'
        self.assertEqual(diagnostic, provision.provider_diagnostic(io.BytesIO(message)))
        error = provision.ProviderHTTPError(400, "POST", "/private/apps/oidc", diagnostic)
        self.assertIn("PROJECT-msNebo", str(error))
        self.assertNotIn("private", str(error))
        for data in (b"private", b'{"details":[{"id":"private"}]}', b"[]", b" " * 16384 + raw.encode()):
            self.assertEqual(provision.provider_diagnostic(io.BytesIO(data)), "")
