package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/validation"
	"github.com/joho/godotenv"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/v2"
)

const envPrefix = "HEALTHOS_"

type Config struct {
	Environment string     `koanf:"environment" validate:"required,oneof=development test production"`
	Container   bool       `koanf:"container"`
	HTTP        HTTPConfig `koanf:"http" validate:"required"`
	Log         LogConfig  `koanf:"log" validate:"required"`
}

type HTTPConfig struct {
	Address string `koanf:"address" validate:"required,hostname_port"`
}

type LogConfig struct {
	Level string `koanf:"level" validate:"required,oneof=trace debug info warn error fatal"`
}

func configKey(key string) string {
	key = strings.ToLower(strings.TrimPrefix(key, envPrefix))
	return strings.ReplaceAll(key, "_", ".")
}

// Load reads an optional local development file without changing the process
// environment. Deployment variables take precedence over file values.
func Load() (Config, error) {
	return load(".env")
}

func load(dotenvPath string) (Config, error) {
	k := koanf.New(".")
	if err := k.Set("environment", "development"); err != nil {
		return Config{}, fmt.Errorf("set environment default: %w", err)
	}
	if err := k.Set("log.level", "info"); err != nil {
		return Config{}, fmt.Errorf("set log level default: %w", err)
	}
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
		for key, value := range values {
			if strings.HasPrefix(key, envPrefix) {
				if err := k.Set(configKey(key), value); err != nil {
					return Config{}, errors.New("invalid local dotenv configuration")
				}
			}
		}
	}
	if err := k.Load(env.Provider(".", env.Opt{
		Prefix: envPrefix,
		TransformFunc: func(key, value string) (string, any) {
			return configKey(key), value
		},
	}), nil); err != nil {
		return Config{}, errors.New("environment configuration could not be loaded")
	}

	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return Config{}, fmt.Errorf("configuration decoding failed: %w", err)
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
	if err := validation.Struct(cfg); err != nil {
		return Config{}, errors.New("configuration is invalid")
	}
	return cfg, nil
}
