package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"HEALTHOS_LOAD_DOTENV", "HEALTHOS_CONTAINER", "HEALTHOS_ENVIRONMENT",
		"HEALTHOS_HTTP_ADDRESS", "HEALTHOS_LOG_LEVEL",
		"HEALTHOS_RECOVERY_TTL", "HEALTHOS_RECOVERY_COOLDOWN", "HEALTHOS_RECOVERY_PER_HOUR",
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

func TestLoadRejectsInvalidEnvironmentAndHTTPAddress(t *testing.T) {
	for _, test := range []struct {
		name  string
		key   string
		value string
	}{
		{name: "environment", key: "HEALTHOS_ENVIRONMENT", value: "staging"},
		{name: "container", key: "HEALTHOS_CONTAINER", value: "invalid"},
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
	if _, err := Load(); err == nil {
		t.Fatal("production was allowed to use local HTTP configuration")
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

func TestVerificationPolicy(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("HEALTHOS_VERIFICATION_TTL", "20m")
	t.Setenv("HEALTHOS_VERIFICATION_COOLDOWN", "90s")
	t.Setenv("HEALTHOS_VERIFICATION_PER_HOUR", "3")
	cfg, err := Load()
	if err != nil || cfg.Verification.Lifetime != 20*time.Minute || cfg.Verification.Cooldown != 90*time.Second || cfg.Verification.PerHour != 3 {
		t.Fatal("verification policy")
	}

	for _, key := range []string{"HEALTHOS_VERIFICATION_TTL", "HEALTHOS_VERIFICATION_COOLDOWN", "HEALTHOS_VERIFICATION_PER_HOUR"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "0")
			if _, err := Load(); err == nil {
				t.Fatal("accepted zero")
			}
		})
	}
}

func TestRecoveryPolicyIsIndependentAndValidated(t *testing.T) {
	clearConfigEnvironment(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Recovery.Lifetime != 30*time.Minute || cfg.Recovery.Cooldown != time.Minute || cfg.Recovery.PerHour != 5 {
		t.Fatalf("unexpected recovery defaults: %+v", cfg.Recovery)
	}

	t.Setenv("HEALTHOS_VERIFICATION_TTL", "10m")
	t.Setenv("HEALTHOS_RECOVERY_TTL", "45m")
	t.Setenv("HEALTHOS_RECOVERY_COOLDOWN", "2m")
	t.Setenv("HEALTHOS_RECOVERY_PER_HOUR", "4")
	cfg, err = Load()
	if err != nil || cfg.Verification.Lifetime != 10*time.Minute ||
		cfg.Recovery.Lifetime != 45*time.Minute || cfg.Recovery.Cooldown != 2*time.Minute || cfg.Recovery.PerHour != 4 {
		t.Fatalf("policies were coupled or invalid: %+v %v", cfg, err)
	}

	for _, key := range []string{"HEALTHOS_RECOVERY_TTL", "HEALTHOS_RECOVERY_COOLDOWN", "HEALTHOS_RECOVERY_PER_HOUR"} {
		t.Run(key, func(t *testing.T) {
			clearConfigEnvironment(t)
			t.Setenv(key, "0")
			if _, err := Load(); err == nil {
				t.Fatal("accepted invalid recovery policy")
			}
		})
	}
}
