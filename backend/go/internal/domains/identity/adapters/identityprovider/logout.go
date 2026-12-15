package identityprovider

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/coreos/go-oidc/v3/oidc"
)

const backchannelEvent = "http://schemas.openid.net/event/backchannel-logout"

// VerifyLogoutToken verifies a ZITADEL logout JWT using the same pinned
// issuer, client audience, signing keys and expiration checks as ID tokens,
// then requires logout-specific claims. No browser cookie is trusted.
func (c *Client) VerifyLogoutToken(ctx context.Context, raw string) ([32]byte, error) {
	if len(raw) == 0 || len(raw) > 16<<10 {
		return [32]byte{}, ErrInvalidCallback
	}
	token, err := c.verifier.Verify(oidc.ClientContext(ctx, c.httpClient), raw)
	if err != nil {
		var transport *url.Error
		if errors.As(err, &transport) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return [32]byte{}, dependencyError(err)
		}
		return [32]byte{}, ErrInvalidCallback
	}
	if len(token.Audience) != 1 || token.Audience[0] != c.oauth.ClientID || token.IssuedAt.IsZero() || token.IssuedAt.After(c.clock().UTC().Add(time.Minute)) || !token.Expiry.After(token.IssuedAt) || token.Expiry.Sub(token.IssuedAt) > 20*time.Minute {
		return [32]byte{}, ErrInvalidCallback
	}
	var claims map[string]json.RawMessage
	if err := token.Claims(&claims); err != nil {
		return [32]byte{}, ErrInvalidCallback
	}
	return logoutBinding(token.Issuer, token.Subject, claims)
}

func logoutBinding(issuer, subject string, claims map[string]json.RawMessage) ([32]byte, error) {
	if _, hasNonce := claims["nonce"]; hasNonce {
		return [32]byte{}, ErrInvalidCallback
	}
	var sid, jti string
	if json.Unmarshal(claims["sid"], &sid) != nil || json.Unmarshal(claims["jti"], &jti) != nil || jti == "" || len(jti) > 512 {
		return [32]byte{}, ErrInvalidCallback
	}
	var events map[string]json.RawMessage
	if json.Unmarshal(claims["events"], &events) != nil {
		return [32]byte{}, ErrInvalidCallback
	}
	var event map[string]json.RawMessage
	if json.Unmarshal(events[backchannelEvent], &event) != nil || event == nil {
		return [32]byte{}, ErrInvalidCallback
	}
	// ZITADEL supplies both sub and sid. Reject subject-only logout rather
	// than broadening it into a global account revocation.
	digest, err := domain.ProviderSessionDigest(issuer, subject, sid)
	if err != nil {
		return [32]byte{}, ErrInvalidCallback
	}
	return digest, nil
}
