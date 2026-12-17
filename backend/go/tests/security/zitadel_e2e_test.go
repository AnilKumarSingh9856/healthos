package security

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/AnilKumarSingh9856/healthos/backend/go/tests/testkit"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	localAPI    = "http://localhost:18080"
	localIssuer = "http://localhost:18081"
)

type syntheticCredentials struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type liveConfig struct {
	credentials syntheticCredentials
	loginPAT    string
	runtimeDSN  string
	cleanupDSN  string
}

func liveEnvironment(t *testing.T) liveConfig {
	t.Helper()
	base := os.Getenv("HEALTHOS_E2E_API_BASE")
	issuer := os.Getenv("HEALTHOS_E2E_OIDC_ISSUER")
	credentialFile := os.Getenv("HEALTHOS_E2E_IDENTITY_CREDENTIAL_FILE")
	patFile := os.Getenv("HEALTHOS_E2E_LOGIN_PAT_FILE")
	runtimeDSN := os.Getenv("HEALTHOS_TEST_CONTROL_DATABASE_URL")
	cleanupDSN := os.Getenv("HEALTHOS_TEST_CONTROL_CLEANUP_DATABASE_URL")
	testkit.RequireLive(t, base != "" && issuer != "" && credentialFile != "" && patFile != "" && runtimeDSN != "" && cleanupDSN != "", "configure local synthetic ZITADEL and database fixtures")
	if base != localAPI || issuer != localIssuer {
		t.Fatal("refusing non-local identity test endpoints")
	}
	testkit.CheckControlDSN(t, runtimeDSN, "control_app")
	testkit.CheckControlDSN(t, cleanupDSN, "control_migrator")
	credBytes := readPrivateFile(t, credentialFile)
	var credentials syntheticCredentials
	if err := json.Unmarshal(credBytes, &credentials); err != nil {
		t.Fatal("invalid synthetic credentials")
	}
	id, err := uuid.Parse(credentials.UserID)
	if err != nil || id.Version() != 4 || !strings.HasPrefix(credentials.Username, "healthos-e2e-") || credentials.Email != credentials.Username+"@example.invalid" || credentials.Password == "" {
		t.Fatal("refusing non-synthetic identity fixture")
	}
	pat := strings.TrimSpace(string(readPrivateFile(t, patFile)))
	if pat == "" {
		t.Fatal("missing Login V2 service credential")
	}
	return liveConfig{credentials: credentials, loginPAT: pat, runtimeDSN: runtimeDSN, cleanupDSN: cleanupDSN}
}

func readPrivateFile(t *testing.T, path string) []byte {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		t.Fatal("synthetic credential file missing or permissions are unsafe")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("read synthetic credential file")
	}
	return data
}

type authorizationFlow struct {
	client            *http.Client
	callbackURL       *url.URL
	transaction       *http.Cookie
	clientID          string
	providerSessionID string
}

// beginSyntheticAuthorization uses the same documented Session and Callback APIs
// as Login V2. It tests real provider authentication, not browser rendering.
func beginSyntheticAuthorization(t *testing.T, env liveConfig) authorizationFlow {
	t.Helper()
	return beginSyntheticAuthorizationAt(t, env, "/api/v1/auth/login", "")
}

func beginSyntheticAuthorizationAt(t *testing.T, env liveConfig, route, prompt string) authorizationFlow {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal("create synthetic browser cookie jar")
	}
	client := &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(localAPI + route + "?return_to=%2F")
	if err != nil {
		t.Fatal("start synthetic OIDC authorization")
	}
	next, err := resp.Location()
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusFound || originOf(next.String()) != localIssuer || next.Path != "/oauth/v2/authorize" {
		t.Fatal("authorization did not reach the configured provider")
	}
	q := next.Query()
	clientID := q.Get("client_id")
	if !strings.Contains(" "+q.Get("scope")+" ", " phone ") || q.Get("prompt") != prompt || clientID == "" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("nonce") == "" || q.Get("redirect_uri") != localAPI+"/api/v1/auth/callback" {
		t.Fatal("authorization request does not contain required OIDC/PKCE parameters")
	}

	// Follow only trusted provider redirects until the Login V2 auth request.
	authRequest := ""
	for i := 0; i < 6; i++ {
		if originOf(next.String()) != localIssuer {
			t.Fatal("refusing unexpected identity redirect")
		}
		if strings.HasPrefix(next.Path, "/ui/v2/login") {
			authRequest = next.Query().Get("authRequest")
			if authRequest != "" {
				break
			}
		}
		resp, err = client.Get(next.String())
		if err != nil {
			t.Fatal("request local ZITADEL authorization")
		}
		next, err = resp.Location()
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode < 300 || resp.StatusCode >= 400 {
			t.Fatal("provider did not redirect to Login V2")
		}
	}
	if authRequest == "" || !strings.HasPrefix(authRequest, "V2_") || len(authRequest) > 200 {
		t.Fatal("missing Login V2 authorization request")
	}

	var session struct {
		ID    string `json:"sessionId"`
		Token string `json:"sessionToken"`
	}
	callLoginAPI(t, client, env.loginPAT, http.MethodPost, "/v2/sessions", map[string]any{
		"checks": map[string]any{
			"user":     map[string]string{"userId": env.credentials.UserID},
			"password": map[string]string{"password": env.credentials.Password},
		},
		"lifetime": "600s",
	}, &session)
	if session.ID == "" || session.Token == "" {
		t.Fatal("provider did not establish a synthetic session")
	}
	var finalized struct {
		URL string `json:"callbackUrl"`
	}
	callLoginAPI(t, client, env.loginPAT, http.MethodPost, "/v2/oidc/auth_requests/"+url.PathEscape(authRequest), map[string]any{
		"session": map[string]string{"sessionId": session.ID, "sessionToken": session.Token},
	}, &finalized)
	callback, err := url.Parse(finalized.URL)
	if err != nil || originOf(finalized.URL) != localAPI || callback.Path != "/api/v1/auth/callback" || callback.Query().Get("code") == "" || callback.Query().Get("state") != q.Get("state") {
		t.Fatal("provider did not return the registered callback")
	}
	for _, cookie := range jar.Cookies(callback) {
		if cookie.Name == "healthos_oidc_tx" {
			return authorizationFlow{client: client, callbackURL: callback, transaction: cookie, clientID: clientID, providerSessionID: session.ID}
		}
	}
	t.Fatal("authorization transaction cookie is missing")
	return authorizationFlow{}
}

func closeResponse(t *testing.T, body io.Closer) {
	t.Helper()
	if err := body.Close(); err != nil {
		t.Error("failed to close test response")
	}
}

func callLoginAPI(t *testing.T, client *http.Client, pat, method, path string, body, result any) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal("encode synthetic provider request")
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, localIssuer+path, payload)
	if err != nil {
		t.Fatal("prepare synthetic provider request")
	}
	req.Header.Set("Authorization", "Bearer "+pat)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal("local provider request failed")
	}
	defer closeResponse(t, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("synthetic provider request returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result); err != nil {
		t.Fatal("invalid synthetic provider response")
	}
}

func completeFlow(t *testing.T, flow authorizationFlow) {
	t.Helper()
	resp, err := flow.client.Get(flow.callbackURL.String())
	if err != nil {
		t.Fatal("complete HealthOS callback")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("valid callback returned HTTP %d", resp.StatusCode)
	}
}

type profileEnvelope struct {
	Data struct {
		ID       uuid.UUID `json:"id"`
		PublicID string    `json:"public_id"`
		Profile  struct {
			FamilyName  *string `json:"family_name"`
			DisplayName string  `json:"display_name"`
			Version     int64   `json:"version"`
			Email       string  `json:"email"`
		} `json:"profile"`
	} `json:"data"`
}

func readProfile(t *testing.T, client *http.Client) profileEnvelope {
	t.Helper()
	resp, err := client.Get(localAPI + "/api/v1/me")
	if err != nil {
		t.Fatal("read authenticated profile")
	}
	defer closeResponse(t, resp.Body)
	var result profileEnvelope
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || result.Data.ID == uuid.Nil || identifier.ValidatePublicID(result.Data.PublicID, identifier.UserPrefix) != nil {
		t.Fatalf("authenticated profile failed or invalid response (HTTP %d)", resp.StatusCode)
	}
	return result
}

func TestZitadelAuthorizationCodePKCEAndNegativeCases(t *testing.T) {
	env := liveEnvironment(t)
	// The fixture has completed real provider email-code verification before
	// this test. Enter through registration, then exercise normal re-login.
	flow := beginSyntheticAuthorizationAt(t, env, "/api/v1/auth/register", "create")
	completeFlow(t, flow)
	first := readProfile(t, flow.client)
	if first.Data.ID.Version() != 7 || first.Data.ID.Variant() != uuid.RFC4122 {
		t.Error("first registration must return a HealthOS UUIDv7 independent of the provider fixture")
	}
	if first.Data.Profile.Email != env.credentials.Email {
		t.Fatal("verified provider email was not synchronized to the application profile")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		pool, err := pgxpool.New(ctx, env.cleanupDSN)
		if err != nil {
			t.Error("connect to synthetic fixture cleanup database")
			return
		}
		defer pool.Close()
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM healthos.user_identities WHERE user_id=$1 AND issuer=$2 AND subject=$3`, first.Data.ID, localIssuer, env.credentials.UserID).Scan(&count); err != nil || count != 1 {
			t.Error("refusing cleanup of an unverified user mapping")
			return
		}
		for _, query := range []string{
			`DELETE FROM healthos.application_sessions WHERE user_id=$1`,
			`DELETE FROM healthos.user_contacts WHERE user_id=$1`,
			`DELETE FROM healthos.user_profiles WHERE user_id=$1`,
			`DELETE FROM healthos.user_identities WHERE user_id=$1`,
			`DELETE FROM healthos.users WHERE id=$1`,
		} {
			if _, err := pool.Exec(ctx, query, first.Data.ID); err != nil {
				t.Error("synthetic identity cleanup failed")
				return
			}
		}
	})

	assertVerifiedSyntheticPhone(t, flow.client)

	replay, err := http.NewRequest(http.MethodGet, flow.callbackURL.String(), nil)
	if err != nil {
		t.Fatal("prepare synthetic callback replay")
	}
	replay.AddCookie(flow.transaction)
	replayClient := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := replayClient.Do(replay)
	if err != nil {
		t.Fatal("submit callback replay")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replayed callback returned HTTP %d", resp.StatusCode)
	}

	patch, err := http.NewRequest(http.MethodPatch, localAPI+"/api/v1/me", strings.NewReader(`{"display_name":"","family_name":null}`))
	if err != nil {
		t.Fatal("prepare synthetic profile patch")
	}
	patch.Header.Set("Origin", localAPI)
	patch.Header.Set("Content-Type", "application/json")
	resp, err = flow.client.Do(patch)
	if err != nil {
		t.Fatal("update synthetic profile")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("profile PATCH returned HTTP %d", resp.StatusCode)
	}

	second := beginSyntheticAuthorizationAt(t, env, "/api/v1/auth/recover", "login")
	completeFlow(t, second)
	profile := readProfile(t, second.client)
	if profile.Data.ID != first.Data.ID || profile.Data.PublicID != first.Data.PublicID || profile.Data.Profile.FamilyName != nil || profile.Data.Profile.DisplayName != "" {
		t.Fatal("repeated login changed identity or repopulated a cleared profile")
	}

	resp, err = second.client.Get(localAPI + "/api/v1/me/sessions")
	if err != nil {
		t.Fatal("list application sessions")
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || bytes.Contains(body, []byte(env.credentials.Password)) || bytes.Contains(body, []byte("token_digest")) {
		t.Fatal("session listing failed or exposed credential material")
	}

	logout, err := http.NewRequest(http.MethodPost, localAPI+"/api/v1/auth/logout", nil)
	if err != nil {
		t.Fatal("prepare logout")
	}
	logout.Header.Set("Origin", localAPI)
	resp, err = second.client.Do(logout)
	if err != nil {
		t.Fatal("logout application session")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout returned HTTP %d", resp.StatusCode)
	}
	resp, err = second.client.Get(localAPI + "/api/v1/me")
	if err != nil {
		t.Fatal("verify revoked session")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("revoked session remained authenticated")
	}

	// Single-session logout must leave the other session usable.
	readProfile(t, flow.client)
	third := beginSyntheticAuthorization(t, env)
	completeFlow(t, third)
	readProfile(t, third.client)

	// Terminate a separate provider session through ZITADEL itself. Its
	// signed asynchronous notification must revoke only that SSO binding.
	fourth := beginSyntheticAuthorization(t, env)
	completeFlow(t, fourth)
	readProfile(t, fourth.client)
	var terminated map[string]any
	callLoginAPI(t, fourth.client, env.loginPAT, http.MethodDelete, "/v2/sessions/"+url.PathEscape(fourth.providerSessionID), nil, &terminated)
	deadline := time.Now().Add(45 * time.Second)
	for {
		result, err := fourth.client.Get(localAPI + "/api/v1/me")
		if err != nil {
			t.Fatal("check upstream session revocation")
		}
		_ = result.Body.Close()
		if result.StatusCode == http.StatusUnauthorized {
			break
		}
		if result.StatusCode != http.StatusOK || time.Now().After(deadline) {
			t.Fatal("signed provider session termination did not reach HealthOS")
		}
		time.Sleep(time.Second)
	}
	readProfile(t, flow.client)
	readProfile(t, third.client)

	logoutAll, err := http.NewRequest(http.MethodPost, localAPI+"/api/v1/auth/logout-all", nil)
	if err != nil {
		t.Fatal("prepare logout all")
	}
	logoutAll.Header.Set("Origin", "https://untrusted.example")
	resp, err = flow.client.Do(logoutAll)
	if err != nil {
		t.Fatal("exercise logout-all origin check")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatal("cross-origin logout-all was not denied")
	}
	readProfile(t, third.client)

	logoutAll.Header.Set("Origin", localAPI)
	resp, err = flow.client.Do(logoutAll)
	if err != nil {
		t.Fatal("revoke all application sessions")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout-all returned HTTP %d", resp.StatusCode)
	}
	for _, client := range []*http.Client{flow.client, third.client} {
		resp, err = client.Get(localAPI + "/api/v1/me")
		if err != nil {
			t.Fatal("verify revoked application sessions")
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatal("logout-all left an application session authenticated")
		}
	}

	resp, err = replayClient.Get(localAPI + "/api/v1/auth/callback?code=synthetic&state=wrong")
	if err != nil {
		t.Fatal("exercise missing transaction case")
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatal("missing transaction was not rejected")
	}
}

func assertVerifiedSyntheticPhone(t *testing.T, client *http.Client) {
	t.Helper()
	resp, err := client.Get(localAPI + "/api/v1/me/contacts")
	if err != nil {
		t.Fatal("read authenticated contact list")
	}
	defer closeResponse(t, resp.Body)
	var result struct {
		Data []struct {
			Type       string     `json:"type"`
			Value      string     `json:"value"`
			VerifiedAt *time.Time `json:"verified_at"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil {
		t.Fatal("contact list failed")
	}
	count := 0
	for _, contact := range result.Data {
		if contact.Type == "phone" {
			count++
			if contact.Value != "+12025550102" || contact.VerifiedAt == nil {
				t.Fatal("verified provider phone was not synchronized")
			}
		}
	}
	if count != 1 {
		t.Fatal("expected exactly one verified synthetic phone contact")
	}
}

func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
