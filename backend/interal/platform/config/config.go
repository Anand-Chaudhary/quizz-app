package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Env         string
	Addr        string
	DatabaseURL string
	JWTSecret   string
	AccessTTL   time.Duration
	RefreshTTL  time.Duration
}

func Load() (Config, error) {
	return LoadWithAddr(":5000")
}

func LoadWithAddr(defaultAddr string) (Config, error) {
	cfg := Config{
		Env:         getenv("APP_ENV", "development"),
		Addr:        getenv("APP_ADDR", defaultAddr),
		DatabaseURL: getenv("DATABASE_URL", "postgres://quizzapp:quizzapp@localhost:5433/quizzapp?sslmode=disable"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
	}
	var err error
	if cfg.RefreshTTL, err = getDuration("REFRESH_TOKEN_TTL", 7*24*time.Hour); err != nil {
		return Config{}, err
	}

	if cfg.AccessTTL, err = getDuration("ACCESS_TOKEN_TTL", 15*time.Minute); err != nil {
		return Config{}, err
	}

	if cfg.JWTSecret == "" {
		if cfg.Env == "production" {
			return Config{}, fmt.Errorf("JWT_SECRET is required in production")
		}
		cfg.JWTSecret = "dev-only-must-change-in-prod"
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}

func getDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return d, nil
}
