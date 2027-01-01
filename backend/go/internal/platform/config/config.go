package config

import (
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/validation"
	"github.com/joho/godotenv"
)

type Verification struct {
	Lifetime, Cooldown time.Duration
	PerHour            int
}
type Recovery struct {
	Lifetime, Cooldown time.Duration
	PerHour            int
}
type Config struct {
	Verification Verification
	Recovery     Recovery
	JWT          JWT
	Environment  string `validate:"required,oneof=development test production"`
	Container    bool
	HTTP         HTTPConfig `validate:"required"`
	Log          LogConfig  `validate:"required"`
}

type HTTPConfig struct {
	Address string `validate:"required,hostname_port"`
}

type LogConfig struct {
	Level string `validate:"required,oneof=trace debug info warn error fatal"`
}

// Load reads an optional local development file without changing the process
// environment. Deployment variables take precedence over file values.
func Load() (Config, error) {
	return load(".env")
}

func load(dotenvPath string) (Config, error) {
	var file map[string]string
	dotenv := os.Getenv("HEALTHOS_LOAD_DOTENV") == "1"
	if dotenv {
		if environment := os.Getenv("HEALTHOS_ENVIRONMENT"); environment != "" && environment != "development" {
			return Config{}, errors.New("dotenv requires local development")
		}
		if value := os.Getenv("HEALTHOS_CONTAINER"); value != "" {
			if container, err := strconv.ParseBool(value); err != nil || container {
				return Config{}, errors.New("dotenv loading is disabled in containers")
			}
		}
		values, err := godotenv.Read(dotenvPath)
		if err != nil {
			return Config{}, errors.New("explicit local dotenv file could not be loaded")
		}
		file = values
	}
	get := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		if v, ok := file[key]; ok {
			return v
		}
		return fallback
	}
	var cfg Config
	lifetime, e1 := time.ParseDuration(get("HEALTHOS_VERIFICATION_TTL", "30m"))
	cooldown, e2 := time.ParseDuration(get("HEALTHOS_VERIFICATION_COOLDOWN", "60s"))
	perHour, e3 := strconv.Atoi(get("HEALTHOS_VERIFICATION_PER_HOUR", "5"))
	if e1 != nil || e2 != nil || e3 != nil || lifetime < time.Minute || lifetime > 24*time.Hour || cooldown < time.Second || cooldown > time.Hour || perHour < 1 || perHour > 100 {
		return Config{}, errors.New("invalid verification policy")
	}
	cfg.Verification = Verification{Lifetime: lifetime, Cooldown: cooldown, PerHour: perHour}
	recoveryLifetime, e4 := time.ParseDuration(get("HEALTHOS_RECOVERY_TTL", "30m"))
	recoveryCooldown, e5 := time.ParseDuration(get("HEALTHOS_RECOVERY_COOLDOWN", "60s"))
	recoveryPerHour, e6 := strconv.Atoi(get("HEALTHOS_RECOVERY_PER_HOUR", "5"))
	if e4 != nil || e5 != nil || e6 != nil || recoveryLifetime < time.Minute || recoveryLifetime > 24*time.Hour ||
		recoveryCooldown < time.Second || recoveryCooldown > time.Hour || recoveryPerHour < 1 || recoveryPerHour > 100 {
		return Config{}, errors.New("invalid recovery policy")
	}
	cfg.Recovery = Recovery{Lifetime: recoveryLifetime, Cooldown: recoveryCooldown, PerHour: recoveryPerHour}
	cfg.JWT = JWT{Active: get("HEALTHOS_JWT_KID", "dev1"), Previous: get("HEALTHOS_JWT_PREVIOUS_KID", "")}
	cfg.Environment = get("HEALTHOS_ENVIRONMENT", "development")
	cfg.Log.Level = get("HEALTHOS_LOG_LEVEL", "info")
	cfg.HTTP.Address = get("HEALTHOS_HTTP_ADDRESS", "")
	if raw := get("HEALTHOS_CONTAINER", ""); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, errors.New("invalid container flag")
		}
		cfg.Container = value
	}
	if dotenv && (cfg.Container || cfg.Environment != "development") {
		return Config{}, errors.New("dotenv requires local development")
	}
	if cfg.Environment == "production" {
		return Config{}, errors.New("production runtime configuration is not available in this build")
	}
	if cfg.HTTP.Address == "" {
		cfg.HTTP.Address = "127.0.0.1:8080"
		if cfg.Container {
			cfg.HTTP.Address = ":8080"
		}
	}
	if err := validation.New().Struct(cfg); err != nil {
		return Config{}, errors.New("configuration is invalid")
	}
	return cfg, nil
}
