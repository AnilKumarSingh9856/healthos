package config

import (
	"errors"
	"fmt"
	"os"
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

// Load builds immutable runtime configuration. A local .env file is read only
// when HEALTHOS_LOAD_DOTENV=1 and the process is not running in a container.
// The process environment is applied after dotenv values and takes precedence.
func Load() (Config, error) {
	return load(".env")
}

func load(dotenvPath string) (Config, error) {
	if os.Getenv("HEALTHOS_LOAD_DOTENV") == "1" {
		if os.Getenv(envPrefix+"CONTAINER") == "1" {
			return Config{}, errors.New("dotenv loading is disabled in containers")
		}
		if err := godotenv.Load(dotenvPath); err != nil {
			return Config{}, errors.New("explicit local dotenv file could not be loaded")
		}
	}

	k := koanf.New(".")
	k.Set("environment", "development")
	k.Set("log.level", "info")
	if err := k.Load(env.Provider(".", env.Opt{
		Prefix: envPrefix,
		TransformFunc: func(key, value string) (string, any) {
			key = strings.TrimPrefix(key, envPrefix)
			return strings.ReplaceAll(strings.ToLower(key), "_", "."), value
		},
	}), nil); err != nil {
		return Config{}, errors.New("environment configuration could not be loaded")
	}

	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return Config{}, fmt.Errorf("configuration decoding failed: %w", err)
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
