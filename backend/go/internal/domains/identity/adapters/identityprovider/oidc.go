package identityprovider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var ErrInvalidCallback = apperror.ErrUnauthenticated

const (
	loginTransactionTTL = 5 * time.Minute
	randomValueBytes    = 32
)

type OIDCConfig struct {
	Issuer      string
	ClientID    string
	RedirectURL string
}

type Client struct {
	provider     *oidc.Provider
	issuer       string
	verifier     *oidc.IDTokenVerifier
	oauth        oauth2.Config
	httpClient   *http.Client
	transactions application.LoginTransactionRepository
	clock        func() time.Time
	onFailure    func(context.Context, string)
}

func New(ctx context.Context, cfg OIDCConfig, transactions application.LoginTransactionRepository) (*Client, error) {
	return NewWithHTTPClient(ctx, cfg, transactions, http.DefaultClient)
}

func NewWithHTTPClient(ctx context.Context, cfg OIDCConfig, transactions application.LoginTransactionRepository, client *http.Client) (*Client, error) {
	return NewWithObserver(ctx, cfg, transactions, client, nil)
}

func NewWithObserver(ctx context.Context, cfg OIDCConfig, transactions application.LoginTransactionRepository, client *http.Client, onFailure func(context.Context, string)) (*Client, error) {
	ctx = oidc.ClientContext(ctx, client)
	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, dependencyError(err)
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID})
	endpoint := provider.Endpoint()
	// Public PKCE clients authenticate through the client_id form parameter.
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &Client{
		provider:     provider,
		issuer:       cfg.Issuer,
		verifier:     verifier,
		oauth:        oauth2.Config{ClientID: cfg.ClientID, Endpoint: endpoint, RedirectURL: cfg.RedirectURL, Scopes: []string{oidc.ScopeOpenID, "profile", "email", "phone"}},
		httpClient:   client,
		transactions: transactions,
		clock:        time.Now,
		onFailure:    onFailure,
	}, nil
}

// AccountSettingsURL is the provider's fixed self-service profile URL.
// It accepts no caller-controlled redirect or provider identifier.
func (c *Client) AccountSettingsURL() string {
	return c.issuer + "/ui/console/users/me"
}

func (c *Client) Begin(ctx context.Context, returnTo string) (string, string, error) {
	return c.begin(ctx, returnTo)
}

// BeginRegistration delegates registration to the provider's hosted UI.
// BeginRecovery starts fresh hosted authentication, where the provider
// offers its password recovery flow. It does not accept an account identifier.
func (c *Client) BeginRecovery(ctx context.Context, returnTo string) (string, string, error) {
	return c.begin(ctx, returnTo, oauth2.SetAuthURLParam("prompt", "login"))
}

func (c *Client) BeginRegistration(ctx context.Context, returnTo string) (string, string, error) {
	return c.begin(ctx, returnTo, oauth2.SetAuthURLParam("prompt", "create"))
}

func (c *Client) begin(ctx context.Context, returnTo string, options ...oauth2.AuthCodeOption) (string, string, error) {
	state, err := randomValue()
	if err != nil {
		return "", "", apperror.Wrap(err, apperror.CodeInternal)
	}
	nonce, err := randomValue()
	if err != nil {
		return "", "", apperror.Wrap(err, apperror.CodeInternal)
	}
	verifier := oauth2.GenerateVerifier()
	id, err := randomValue()
	if err != nil {
		return "", "", apperror.Wrap(err, apperror.CodeInternal)
	}
	now := c.clock().UTC()
	tx := application.LoginTransaction{ID: id, StateDigest: sha256.Sum256([]byte(state)), Nonce: nonce, Verifier: verifier, ReturnTo: returnTo, ExpiresAt: now.Add(loginTransactionTTL)}
	if err := c.transactions.CreateLoginTransaction(ctx, tx); err != nil {
		return "", "", dependencyError(err)
	}
	options = append(options, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce))
	url := c.oauth.AuthCodeURL(state, options...)
	return url, id, nil
}

func (c *Client) Complete(ctx context.Context, transactionID, state, code string) (application.VerifiedIdentity, string, error) {
	if transactionID == "" || state == "" || code == "" {
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	tx, ok, err := c.transactions.ConsumeLoginTransaction(ctx, transactionID, c.clock().UTC())
	if err != nil {
		c.fail(ctx, "transaction")
		return application.VerifiedIdentity{}, "", dependencyError(err)
	}
	if !ok {
		c.fail(ctx, "transaction")
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	want := sha256.Sum256([]byte(state))
	if subtle.ConstantTimeCompare(tx.StateDigest[:], want[:]) != 1 {
		c.fail(ctx, "state")
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c.httpClient)
	token, err := c.oauth.Exchange(ctx, code, oauth2.VerifierOption(tx.Verifier))
	if err != nil {
		stage := "code_exchange"
		var retrieve *oauth2.RetrieveError
		if errors.As(err, &retrieve) {
			stage = "code_exchange_provider_error"
			switch retrieve.ErrorCode {
			case "invalid_grant":
				stage = "code_exchange_invalid_grant"
			case "invalid_client":
				stage = "code_exchange_invalid_client"
			case "unauthorized_client":
				stage = "code_exchange_unauthorized_client"
			case "unsupported_grant_type":
				stage = "code_exchange_unsupported_grant"
			}
		} else {
			var transportError *url.Error
			switch {
			case errors.As(err, &transportError):
				stage = "code_exchange_transport"
			case errors.Is(err, context.DeadlineExceeded):
				stage = "code_exchange_timeout"
			default:
				stage = "code_exchange_other"
			}
		}
		c.fail(ctx, stage)
		if !errors.As(err, &retrieve) || retrieve.Response != nil && (retrieve.Response.StatusCode >= http.StatusInternalServerError || retrieve.Response.StatusCode == http.StatusTooManyRequests) {
			return application.VerifiedIdentity{}, "", dependencyError(err)
		}
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		c.fail(ctx, "id_token_missing")
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	idToken, err := c.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		c.fail(ctx, "token_verification")
		var transportError *url.Error
		if errors.As(err, &transportError) || errors.Is(err, context.DeadlineExceeded) {
			return application.VerifiedIdentity{}, "", dependencyError(err)
		}
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(tx.Nonce)) != 1 {
		c.fail(ctx, "token_verification")
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	var claims identityClaims
	if err := idToken.Claims(&claims); err != nil {
		c.fail(ctx, "claims")
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	// Standard OIDC providers may return profile/email claims only at UserInfo.
	// Never use those claims unless the subject exactly matches the verified ID token.
	// Always request a fresh subject-bound phone snapshot. A missing phone
	// in the requested scope must not preserve stale verification.
	info, err := c.provider.UserInfo(oidc.ClientContext(ctx, c.httpClient), oauth2.StaticTokenSource(token))
	if err != nil {
		c.fail(ctx, "userinfo")
		return application.VerifiedIdentity{}, "", dependencyError(err)
	}
	if info.Subject != idToken.Subject {
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	var userInfoClaims identityClaims
	if err := info.Claims(&userInfoClaims); err != nil {
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	phone := domain.PhoneObservation{Number: userInfoClaims.PhoneNumber, Verified: userInfoClaims.PhoneVerified, ObservedAt: c.clock().UTC()}
	if err := claims.mergeUserInfo(userInfoClaims); err != nil {
		c.fail(ctx, "claims_conflict")
		return application.VerifiedIdentity{}, "", ErrInvalidCallback
	}
	verified := application.VerifiedIdentity{Issuer: idToken.Issuer, Subject: idToken.Subject, DisplayName: claims.Name, GivenName: claims.GivenName, FamilyName: claims.FamilyName, EmailVerified: claims.EmailVerified, Phone: &phone, ProviderSID: claims.SessionID}
	if claims.EmailVerified {
		verified.Email = claims.Email
	}
	return verified, tx.ReturnTo, nil
}

type identityClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	PhoneNumber   string `json:"phone_number"`
	PhoneVerified bool   `json:"phone_number_verified"`
	SessionID     string `json:"sid"`
}

// mergeUserInfo only trusts verification attached to the same explicit email
// in a single claims document. A missing claim cannot inherit verification
// from a different response.
func (c *identityClaims) mergeUserInfo(info identityClaims) error {
	if info.Email != "" {
		if c.Email != "" && c.Email != info.Email {
			return ErrInvalidCallback
		}
		c.Email, c.EmailVerified = info.Email, info.EmailVerified
	}
	if info.Name != "" {
		c.Name = info.Name
	}
	if info.GivenName != "" {
		c.GivenName = info.GivenName
	}
	if info.FamilyName != "" {
		c.FamilyName = info.FamilyName
	}
	return nil
}

func (c *Client) fail(ctx context.Context, stage string) {
	if c.onFailure != nil {
		c.onFailure(ctx, stage)
	}
}

func dependencyError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return apperror.Wrap(err, apperror.CodeCanceled)
	case errors.Is(err, context.DeadlineExceeded):
		return apperror.Wrap(err, apperror.CodeTimeout)
	}
	var transportError *url.Error
	if errors.As(err, &transportError) && transportError.Timeout() {
		return apperror.Wrap(err, apperror.CodeTimeout)
	}
	if code, ok := apperror.CodeOf(err); ok {
		return apperror.Wrap(err, code)
	}
	return apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func randomValue() (string, error) {
	buf := make([]byte, randomValueBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	value := base64.RawURLEncoding.EncodeToString(buf)
	clear(buf)
	return value, nil
}
