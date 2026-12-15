package security

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
)

func TestZitadelOIDCTokenVerifierRejectsInvalidTokens(t *testing.T) {
	env := liveEnvironment(t)
	issuer := localIssuer
	runtimeDSN, cleanupDSN := env.runtimeDSN, env.cleanupDSN

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	runtimePool, err := pgxpool.New(ctx, runtimeDSN)
	if err != nil {
		t.Fatal("connect to control_app identity test database")
	}
	t.Cleanup(func() { runtimePool.Close() })
	cleanupPool, err := pgxpool.New(ctx, cleanupDSN)
	if err != nil {
		t.Fatal("connect to control_migrator cleanup database")
	}
	t.Cleanup(func() { cleanupPool.Close() })

	flow := beginSyntheticAuthorization(t, env)
	callbackURL, transactionCookie, clientID := flow.callbackURL, flow.transaction, flow.clientID
	digest := sha256.Sum256([]byte(transactionCookie.Value))
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := cleanupPool.Exec(cleanup, `DELETE FROM healthos.oidc_login_transactions WHERE id_digest=$1`, digest[:]); err != nil {
			t.Errorf("clean synthetic OIDC login transaction: %v", err)
		}
	})
	var verifier, nonce string
	if err := runtimePool.QueryRow(ctx, `SELECT pkce_verifier,nonce FROM healthos.oidc_login_transactions WHERE id_digest=$1`, digest[:]).Scan(&verifier, &nonce); err != nil {
		t.Fatal("read only the synthetic login transaction required for token verification")
	}

	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		t.Fatal("load configured local OIDC provider metadata")
	}
	code := callbackURL.Query().Get("code")
	if code == "" || clientID == "" {
		t.Fatal("authorization callback or registered client identifier is missing")
	}
	redirectURL := *callbackURL
	redirectURL.RawQuery = ""
	redirectURL.Fragment = ""
	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	oauth := oauth2.Config{
		ClientID:    clientID,
		Endpoint:    endpoint,
		RedirectURL: redirectURL.String(),
		Scopes:      []string{oidc.ScopeOpenID, "profile", "email"},
	}
	token, err := oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		t.Fatal("exchange synthetic authorization code using PKCE")
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		t.Fatal("ZITADEL token response did not contain an ID token")
	}

	verified, err := provider.Verifier(&oidc.Config{ClientID: clientID}).Verify(ctx, rawIDToken)
	if err != nil {
		t.Fatal("real ZITADEL ID token failed issuer, audience, signature, or expiry verification")
	}
	if verified.Issuer != issuer || verified.Nonce != nonce || verified.Subject != env.credentials.UserID {
		t.Fatal("verified ID token did not match the configured issuer and stored nonce")
	}
	discoveryResponse, err := http.Get(issuer + "/.well-known/openid-configuration")
	if err != nil {
		t.Fatal("read local OIDC discovery metadata")
	}
	var discovery struct {
		JWKSURI string `json:"jwks_uri"`
	}
	err = json.NewDecoder(discoveryResponse.Body).Decode(&discovery)
	_ = discoveryResponse.Body.Close()
	if err != nil || discovery.JWKSURI == "" {
		t.Fatal("local OIDC discovery metadata did not contain a JWKS URI")
	}
	var wrongIssuerServer *httptest.Server
	wrongIssuerServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer":   wrongIssuerServer.URL,
			"jwks_uri": discovery.JWKSURI,
		})
	}))
	defer wrongIssuerServer.Close()
	wrongIssuerProvider, err := oidc.NewProvider(ctx, wrongIssuerServer.URL)
	if err != nil {
		t.Fatal("prepare verifier with a mismatched expected issuer")
	}
	if _, err := wrongIssuerProvider.Verifier(&oidc.Config{ClientID: clientID}).Verify(ctx, rawIDToken); err == nil {
		t.Fatal("ID token with a mismatched issuer was accepted")
	}
	if _, err := provider.Verifier(&oidc.Config{ClientID: clientID + "-invalid"}).Verify(ctx, rawIDToken); err == nil {
		t.Fatal("ID token with a mismatched audience was accepted")
	}
	if _, err := provider.Verifier(&oidc.Config{
		ClientID: clientID,
		Now:      func() time.Time { return verified.Expiry.Add(time.Second) },
	}).Verify(ctx, rawIDToken); err == nil {
		t.Fatal("expired ID token was accepted")
	}
	if _, err := provider.Verifier(&oidc.Config{ClientID: clientID}).Verify(ctx, corruptJWTSignature(rawIDToken)); err == nil {
		t.Fatal("ID token with a modified signature was accepted")
	}
}

func corruptJWTSignature(raw string) string {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[2] == "" {
		return raw
	}
	replacement := byte('A')
	if parts[2][0] == replacement {
		replacement = 'B'
	}
	parts[2] = string(replacement) + parts[2][1:]
	return strings.Join(parts, ".")
}

func TestZitadelCallbackRejectsNonceMismatch(t *testing.T) {
	env := liveEnvironment(t)
	cleanupDSN := env.cleanupDSN
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cleanupDSN)
	if err != nil {
		t.Fatal("connect to dedicated synthetic control database")
	}
	defer pool.Close()

	flow := beginSyntheticAuthorization(t, env)
	client, callbackURL, transactionCookie := flow.client, flow.callbackURL, flow.transaction
	digest := sha256.Sum256([]byte(transactionCookie.Value))
	tag, err := pool.Exec(ctx, `UPDATE healthos.oidc_login_transactions SET nonce=$2 WHERE id_digest=$1`, digest[:], strings.Repeat("x", 43))
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("prepare synthetic nonce mismatch")
	}
	resp, err := client.Get(callbackURL.String())
	if err != nil {
		t.Fatal("submit valid ZITADEL callback with a mismatched stored nonce")
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || !bytes.Contains(body, []byte(`"error_code":"unauthenticated"`)) {
		t.Fatalf("nonce mismatch was not rejected safely: HTTP %d", resp.StatusCode)
	}
}

