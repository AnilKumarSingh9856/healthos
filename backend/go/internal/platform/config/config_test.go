package config

import (
	"os"
	"path/filepath"
	"testing"
)

func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"HEALTHOS_LOAD_DOTENV", "HEALTHOS_CONTAINER", "HEALTHOS_ENVIRONMENT",
		"HEALTHOS_HTTP_ADDRESS", "HEALTHOS_LOG_LEVEL",
		"HEALTHOS_OIDC_ISSUER", "HEALTHOS_OIDC_CLIENT_ID", "HEALTHOS_OIDC_REDIRECT_URL", "HEALTHOS_OIDC_SESSION_HOURS",
	} {
		value, ok := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if ok {
				_ = os.Setenv(key, value)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnvironment(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Environment != "development" || cfg.HTTP.Address != "127.0.0.1:8080" || cfg.Log.Level != "info" || cfg.Container {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadEnvironmentOverridesAndContainerAddress(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("HEALTHOS_CONTAINER", "1")
	t.Setenv("HEALTHOS_ENVIRONMENT", "test")
	t.Setenv("HEALTHOS_LOG_LEVEL", "debug")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Container || cfg.Environment != "test" || cfg.HTTP.Address != ":8080" || cfg.Log.Level != "debug" {
		t.Fatalf("unexpected environment config: %+v", cfg)
	}
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("HEALTHOS_LOG_LEVEL", "verbose")
	if _, err := Load(); err == nil {
		t.Fatal("invalid log level accepted")
	}
}

func TestOIDCEnvironmentConfiguration(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("HEALTHOS_OIDC_ISSUER", "http://localhost:18081")
	t.Setenv("HEALTHOS_OIDC_CLIENT_ID", "healthos-api-dev")
	t.Setenv("HEALTHOS_OIDC_REDIRECT_URL", "http://localhost:18080/api/v1/auth/callback")
	t.Setenv("HEALTHOS_OIDC_SESSION_HOURS", "8")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OIDC.ClientID != "healthos-api-dev" || cfg.OIDC.RedirectURL != "http://localhost:18080/api/v1/auth/callback" || cfg.OIDC.SessionHours != 8 {
		t.Fatalf("OIDC environment fields not decoded: %+v", cfg.OIDC)
	}
}

func TestOIDCConfigurationMustBeComplete(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("HEALTHOS_OIDC_ISSUER", "https://issuer.example")
	if _, err := Load(); err == nil {
		t.Fatal("partial OIDC configuration accepted")
	}
}

func TestLoadRejectsInvalidEnvironmentAndHTTPAddress(t *testing.T) {
	for _, test := range []struct {
		name  string
		key   string
		value string
	}{
		{name: "environment", key: "HEALTHOS_ENVIRONMENT", value: "staging"},
		{name: "http address", key: "HEALTHOS_HTTP_ADDRESS", value: "not a host:port"},
	} {
		t.Run(test.name, func(t *testing.T) {
			clearConfigEnvironment(t)
			t.Setenv(test.key, test.value)
			if _, err := Load(); err == nil {
				t.Fatalf("invalid %s accepted", test.name)
			}
		})
	}
}

func TestLoadRejectsProductionRuntimeConfiguration(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("HEALTHOS_ENVIRONMENT", "production")
	t.Setenv("HEALTHOS_CONTAINER", "1")
	t.Setenv("HEALTHOS_OIDC_ISSUER", "http://localhost:18081")
	t.Setenv("HEALTHOS_OIDC_CLIENT_ID", "healthos-api-dev")
	t.Setenv("HEALTHOS_OIDC_REDIRECT_URL", "http://localhost:18080/api/v1/auth/callback")
	if _, err := Load(); err == nil {
		t.Fatal("production was allowed to use local HTTP/OIDC configuration")
	}
}

func TestInsecureOIDCURLsAreDevelopmentOnly(t *testing.T) {
	for _, test := range []struct {
		name        string
		environment string
		issuer      string
		redirect    string
		wantErr     bool
	}{
		{
			name:        "development loopback",
			environment: "development",
			issuer:      "http://localhost:18081",
			redirect:    "http://127.0.0.1:18080/api/v1/auth/callback",
		},
		{
			name:        "test loopback",
			environment: "test",
			issuer:      "http://localhost:18081",
			redirect:    "http://localhost:18080/api/v1/auth/callback",
			wantErr:     true,
		},
		{
			name:        "development remote HTTP",
			environment: "development",
			issuer:      "http://id.example",
			redirect:    "http://localhost:18080/api/v1/auth/callback",
			wantErr:     true,
		},
		{
			name:        "test HTTPS",
			environment: "test",
			issuer:      "https://id.example/realms/healthos",
			redirect:    "https://api.example/api/v1/auth/callback",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			clearConfigEnvironment(t)
			t.Setenv("HEALTHOS_ENVIRONMENT", test.environment)
			t.Setenv("HEALTHOS_OIDC_ISSUER", test.issuer)
			t.Setenv("HEALTHOS_OIDC_CLIENT_ID", "healthos-api-dev")
			t.Setenv("HEALTHOS_OIDC_REDIRECT_URL", test.redirect)
			_, err := Load()
			if (err != nil) != test.wantErr {
				t.Fatalf("Load() error=%v wantErr=%t", err, test.wantErr)
			}
		})
	}
}

func TestDotenvIsExplicitAndEnvironmentWins(t *testing.T) {
	clearConfigEnvironment(t)
	path := filepath.Join(t.TempDir(), "local.env")
	if err := os.WriteFile(path, []byte("HEALTHOS_LOG_LEVEL=debug\nHEALTHOS_HTTP_ADDRESS=127.0.0.1:9000\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HEALTHOS_LOAD_DOTENV", "1")
	t.Setenv("HEALTHOS_LOG_LEVEL", "warn")
	cfg, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Log.Level != "warn" || cfg.HTTP.Address != "127.0.0.1:9000" {
		t.Fatalf("unexpected dotenv precedence: %+v", cfg)
	}
	if _, ok := os.LookupEnv("HEALTHOS_HTTP_ADDRESS"); ok {
		t.Fatal("dotenv leaked into the process environment")
	}
}

func TestDotenvRestrictedToLocalDevelopment(t *testing.T) {
	for _, tc := range []struct {
		name, container, environment, file string
	}{
		{"container flag", "1", "", ""},
		{"container boolean", "true", "", ""},
		{"test process", "", "test", ""},
		{"file enables container", "", "", "HEALTHOS_CONTAINER=1"},
		{"file enables test", "", "", "HEALTHOS_ENVIRONMENT=test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearConfigEnvironment(t)
			t.Setenv("HEALTHOS_LOAD_DOTENV", "1")
			if tc.container != "" {
				t.Setenv("HEALTHOS_CONTAINER", tc.container)
			}
			if tc.environment != "" {
				t.Setenv("HEALTHOS_ENVIRONMENT", tc.environment)
			}
			path := filepath.Join(t.TempDir(), "local.env")
			if err := os.WriteFile(path, []byte(tc.file), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := load(path); err == nil {
				t.Fatal("accepted dotenv outside local development")
			}
		})
	}
}
