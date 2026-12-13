package security

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
)

func TestKeycloakOIDCTokenVerifierRejectsInvalidTokens(t *testing.T) {
	base := strings.TrimRight(os.Getenv("HEALTHOS_E2E_API_BASE"), "/")
	issuer := os.Getenv("HEALTHOS_E2E_OIDC_ISSUER")
	credentialFile := os.Getenv("HEALTHOS_E2E_IDENTITY_CREDENTIAL_FILE")
	runtimeDSN := os.Getenv("HEALTHOS_TEST_CONTROL_DATABASE_URL")
	cleanupDSN := os.Getenv("HEALTHOS_TEST_CONTROL_CLEANUP_DATABASE_URL")
	if base == "" || issuer == "" || credentialFile == "" || runtimeDSN == "" || cleanupDSN == "" {
		t.Skip("set the synthetic API, issuer, credentials, control_app, and control_migrator environments for Keycloak verification")
	}

	var credentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	data, err := os.ReadFile(credentialFile)
	if err != nil || json.Unmarshal(data, &credentials) != nil || credentials.Username == "" || credentials.Password == "" {
		t.Fatal("read valid local synthetic identity credentials")
	}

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

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal("create local browser cookie jar")
	}
	api, err := url.Parse(base)
	if err != nil {
		t.Fatal("parse local API address")
	}
	client := &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
		CheckRedirect: func(request *http.Request, _ []*http.Request) error {
			if request.URL.Host == api.Host && request.URL.Path == "/api/v1/auth/callback" {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	resp, err := client.Get(base + "/api/v1/auth/login?return_to=%2F")
	if err != nil {
		t.Fatal("start local synthetic authorization flow")
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || !strings.Contains(resp.Request.URL.Path, "/protocol/openid-connect/auth") {
		t.Fatal("authorization flow did not reach the local Keycloak login page")
	}
	clientID := resp.Request.URL.Query().Get("client_id")
	form, err := loginForm(page)
	if err != nil {
		t.Fatal("parse local Keycloak login form")
	}
	form.values.Set("username", credentials.Username)
	form.values.Set("password", credentials.Password)
	loginRequest, err := http.NewRequest(http.MethodPost, form.action, strings.NewReader(form.values.Encode()))
	if err != nil {
		t.Fatal("prepare synthetic Keycloak login")
	}
	loginRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = client.Do(loginRequest)
	if err != nil {
		t.Fatal("submit synthetic Keycloak login")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	callbackURL, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || callbackURL.Host != api.Host || callbackURL.Path != "/api/v1/auth/callback" {
		t.Fatal("Keycloak did not return to the registered local callback")
	}

	var transactionCookie *http.Cookie
	for _, cookie := range jar.Cookies(callbackURL) {
		if cookie.Name == "healthos_oidc_tx" {
			transactionCookie = cookie
			break
		}
	}
	if transactionCookie == nil {
		t.Fatal("authorization transaction cookie is missing")
	}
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
	oauth := oauth2.Config{
		ClientID:    clientID,
		Endpoint:    provider.Endpoint(),
		RedirectURL: redirectURL.String(),
		Scopes:      []string{oidc.ScopeOpenID, "profile", "email"},
	}
	token, err := oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		t.Fatal("exchange synthetic authorization code using PKCE")
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		t.Fatal("Keycloak token response did not contain an ID token")
	}

	verified, err := provider.Verifier(&oidc.Config{ClientID: clientID}).Verify(ctx, rawIDToken)
	if err != nil {
		t.Fatal("real Keycloak ID token failed issuer, audience, signature, or expiry verification")
	}
	if verified.Issuer != issuer || verified.Nonce != nonce {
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

func TestKeycloakCallbackRejectsNonceMismatch(t *testing.T) {
	base := strings.TrimRight(os.Getenv("HEALTHOS_E2E_API_BASE"), "/")
	credentialFile := os.Getenv("HEALTHOS_E2E_IDENTITY_CREDENTIAL_FILE")
	runtimeDSN := os.Getenv("HEALTHOS_TEST_CONTROL_DATABASE_URL")
	cleanupDSN := os.Getenv("HEALTHOS_TEST_CONTROL_CLEANUP_DATABASE_URL")
	if base == "" || credentialFile == "" || runtimeDSN == "" || cleanupDSN == "" {
		t.Skip("set the synthetic API, credentials, control_app, and control_migrator environments for the Keycloak callback test")
	}
	var credentials syntheticCredentials
	data, err := os.ReadFile(credentialFile)
	if err != nil || json.Unmarshal(data, &credentials) != nil || credentials.Username == "" || credentials.Password == "" {
		t.Fatal("read valid local synthetic identity credentials")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cleanupDSN)
	if err != nil {
		t.Fatal("connect to dedicated synthetic control database")
	}
	defer pool.Close()

	client, callbackURL, transactionCookie := beginSyntheticAuthorization(t, base, credentials)
	digest := sha256.Sum256([]byte(transactionCookie.Value))
	tag, err := pool.Exec(ctx, `UPDATE healthos.oidc_login_transactions SET nonce=$2 WHERE id_digest=$1`, digest[:], strings.Repeat("x", 43))
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("prepare synthetic nonce mismatch")
	}
	resp, err := client.Get(callbackURL.String())
	if err != nil {
		t.Fatal("submit valid Keycloak callback with a mismatched stored nonce")
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || !bytes.Contains(body, []byte(`"error_code":"unauthenticated"`)) {
		t.Fatalf("nonce mismatch was not rejected safely: HTTP %d", resp.StatusCode)
	}
}

func beginSyntheticAuthorization(t *testing.T, base string, credentials syntheticCredentials) (*http.Client, *url.URL, *http.Cookie) {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal("create local browser cookie jar")
	}
	api, err := url.Parse(base)
	if err != nil {
		t.Fatal("parse local API address")
	}
	client := &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
		CheckRedirect: func(request *http.Request, _ []*http.Request) error {
			if request.URL.Host == api.Host && request.URL.Path == "/api/v1/auth/callback" {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	resp, err := client.Get(base + "/api/v1/auth/login?return_to=%2F")
	if err != nil {
		t.Fatal("start local synthetic authorization flow")
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || !strings.Contains(resp.Request.URL.Path, "/protocol/openid-connect/auth") {
		t.Fatal("authorization flow did not reach the local Keycloak login page")
	}
	form, err := loginForm(page)
	if err != nil {
		t.Fatal("parse local Keycloak login form")
	}
	form.values.Set("username", credentials.Username)
	form.values.Set("password", credentials.Password)
	loginRequest, err := http.NewRequest(http.MethodPost, form.action, strings.NewReader(form.values.Encode()))
	if err != nil {
		t.Fatal("prepare synthetic Keycloak login")
	}
	loginRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = client.Do(loginRequest)
	if err != nil {
		t.Fatal("submit synthetic Keycloak login")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	callbackURL, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || callbackURL.Host != api.Host || callbackURL.Path != "/api/v1/auth/callback" {
		t.Fatal("Keycloak did not return to the registered local callback")
	}
	for _, cookie := range jar.Cookies(callbackURL) {
		if cookie.Name == "healthos_oidc_tx" {
			return client, callbackURL, cookie
		}
	}
	t.Fatal("authorization transaction cookie is missing")
	return nil, nil, nil
}
