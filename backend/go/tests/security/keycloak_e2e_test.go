package security

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestKeycloakAuthorizationCodePKCEAndNegativeCases(t *testing.T) {
	base := strings.TrimRight(os.Getenv("HEALTHOS_E2E_API_BASE"), "/")
	credentialFile := os.Getenv("HEALTHOS_E2E_IDENTITY_CREDENTIAL_FILE")
	cleanupDSN := os.Getenv("HEALTHOS_TEST_CONTROL_CLEANUP_DATABASE_URL")
	if base == "" || credentialFile == "" || cleanupDSN == "" {
		t.Skip("set the synthetic API, credentials, and control_migrator cleanup URL for the local Keycloak flow")
	}
	credentialBytes, err := os.ReadFile(credentialFile)
	if err != nil {
		t.Fatal("read local synthetic identity credentials")
	}
	var credentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(credentialBytes, &credentials); err != nil || credentials.Username == "" || credentials.Password == "" {
		t.Fatal("invalid local synthetic identity credentials")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cleanupDSN)
	if err != nil {
		t.Fatal("connect to dedicated synthetic control database")
	}
	t.Cleanup(func() { pool.Close() })
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
		CheckRedirect: func(request *http.Request, _ []*http.Request) error {
			if request.URL.Path == "/api/v1/auth/callback" {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	loginURL := base + "/api/v1/auth/login?return_to=%2F"
	resp, err := client.Get(loginURL)
	if err != nil {
		t.Fatal("start local authorization flow")
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal("read Keycloak login page")
	}
	if resp.Request.URL.Host == "" || !strings.Contains(resp.Request.URL.Path, "/protocol/openid-connect/auth") || resp.StatusCode != http.StatusOK {
		t.Fatalf("authorization did not reach Keycloak login page (status %d)", resp.StatusCode)
	}
	form, err := loginForm(page)
	if err != nil {
		t.Fatal("parse Keycloak login form")
	}
	form.values.Set("username", credentials.Username)
	form.values.Set("password", credentials.Password)
	loginPage, err := http.NewRequest(http.MethodPost, form.action, strings.NewReader(form.values.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	loginPage.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = client.Do(loginPage)
	if err != nil {
		t.Fatal("submit synthetic Keycloak credentials")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	callbackURL, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || callbackURL.Path != "/api/v1/auth/callback" {
		t.Fatal("Keycloak did not redirect to the registered callback")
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
	callbackClient := &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	callback, err := callbackClient.Get(callbackURL.String())
	if err != nil {
		t.Fatal("complete local OIDC callback")
	}
	_ = callback.Body.Close()
	if callback.StatusCode != http.StatusSeeOther {
		t.Fatalf("valid OIDC callback returned HTTP %d", callback.StatusCode)
	}
	replayRequest, err := http.NewRequest(http.MethodGet, callbackURL.String(), nil)
	if err != nil {
		t.Fatal("prepare callback replay")
	}
	replayRequest.AddCookie(transactionCookie)
	replayClient := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	replay, err := replayClient.Do(replayRequest)
	if err != nil {
		t.Fatal("submit callback replay")
	}
	_ = replay.Body.Close()
	if replay.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replayed callback returned HTTP %d", replay.StatusCode)
	}
	profile, err := client.Get(base + "/api/v1/me")
	if err != nil {
		t.Fatal("request authenticated profile")
	}
	body, _ := io.ReadAll(io.LimitReader(profile.Body, 1<<20))
	_ = profile.Body.Close()
	if profile.StatusCode != http.StatusOK {
		t.Fatalf("authorization code callback did not establish application session (HTTP %d)", profile.StatusCode)
	}
	if !bytes.Contains(body, []byte(`"id"`)) {
		t.Fatal("authenticated profile response is malformed")
	}
	var envelope struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal("decode authenticated profile envelope")
	}
	userID, err := uuid.Parse(envelope.Data.ID)
	if err != nil {
		t.Fatal("profile response did not contain a valid internal identity")
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, query := range []string{
			`DELETE FROM healthos.application_sessions WHERE user_id=$1`,
			`DELETE FROM healthos.user_profiles WHERE user_id=$1`,
			`DELETE FROM healthos.user_identities WHERE user_id=$1`,
			`DELETE FROM healthos.users WHERE id=$1`,
		} {
			if _, err := pool.Exec(cleanup, query, userID); err != nil {
				t.Errorf("clean synthetic identity database rows: %v", err)
			}
		}
	})

	sessions, err := client.Get(base + "/api/v1/me/sessions")
	if err != nil {
		t.Fatal("list application sessions")
	}
	sessionBody, _ := io.ReadAll(io.LimitReader(sessions.Body, 1<<20))
	_ = sessions.Body.Close()
	if sessions.StatusCode != http.StatusOK || bytes.Contains(sessionBody, []byte(credentials.Password)) {
		t.Fatal("session listing failed or exposed credential material")
	}

	badCallback, err := http.Get(base + "/api/v1/auth/callback?code=synthetic&state=wrong")
	if err != nil {
		t.Fatal("exercise missing transaction negative case")
	}
	_ = badCallback.Body.Close()
	if badCallback.StatusCode != http.StatusBadRequest {
		t.Fatalf("callback without transaction cookie returned HTTP %d", badCallback.StatusCode)
	}

	logout, err := http.NewRequest(http.MethodPost, base+"/api/v1/auth/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	logout.Header.Set("Origin", originOf(base))
	resp, err = client.Do(logout)
	if err != nil {
		t.Fatal("logout application session")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout returned HTTP %d", resp.StatusCode)
	}
	unauthorized, err := client.Get(base + "/api/v1/me")
	if err != nil {
		t.Fatal("verify revoked session")
	}
	_ = unauthorized.Body.Close()
	if unauthorized.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked session remained authenticated: HTTP %d", unauthorized.StatusCode)
	}
}

type form struct {
	action string
	values url.Values
}

type syntheticCredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

var (
	formTag   = regexp.MustCompile(`(?is)<form\b[^>]*id="kc-form-login"[^>]*>`)
	attr      = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)="([^"]*)"`)
	inputTags = regexp.MustCompile(`(?is)<input\b[^>]*>`)
)

func loginForm(page []byte) (form, error) {
	tag := formTag.Find(page)
	if tag == nil {
		return form{}, errors.New("Keycloak login form missing")
	}
	attributes := map[string]string{}
	for _, match := range attr.FindAllSubmatch(tag, -1) {
		attributes[string(match[1])] = html.UnescapeString(string(match[2]))
	}
	action := attributes["action"]
	if action == "" {
		return form{}, errors.New("Keycloak form action missing")
	}
	values := url.Values{}
	for _, input := range inputTags.FindAll(page, -1) {
		fields := map[string]string{}
		for _, match := range attr.FindAllSubmatch(input, -1) {
			fields[string(match[1])] = html.UnescapeString(string(match[2]))
		}
		if fields["name"] != "" && fields["type"] == "hidden" {
			values.Set(fields["name"], fields["value"])
		}
	}
	return form{action: action, values: values}, nil
}

func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
