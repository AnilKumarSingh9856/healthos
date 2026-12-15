package identityprovider

import (
	"encoding/json"
	"testing"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
)

func TestLogoutClaimsRequireEventAndExactSession(t *testing.T) {
	valid := `{"sid":"session","jti":"id","events":{"http://schemas.openid.net/event/backchannel-logout":{}}}`
	want, _ := domain.ProviderSessionDigest("https://id.example", "subject", "session")
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{valid, true},
		{`{"sid":"session","jti":"id","nonce":null,"events":{"http://schemas.openid.net/event/backchannel-logout":{}}}`, false},
		{`{"sid":"session","jti":"id","events":{"http://schemas.openid.net/event/backchannel-logout":null}}`, false},
		{`{"sid":"session","jti":"id","events":{}}`, false},
		{`{"jti":"id","events":{"http://schemas.openid.net/event/backchannel-logout":{}}}`, false},
	} {
		var claims map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tc.body), &claims); err != nil {
			t.Fatal(err)
		}
		got, err := logoutBinding("https://id.example", "subject", claims)
		if (err == nil) != tc.ok || tc.ok && got != want {
			t.Fatal("incorrect logout claim validation")
		}
	}
}
