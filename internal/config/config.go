package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	defaultHTTPAddr = ":8080"

	defaultMusicBrainzBaseURL         = "https://musicbrainz.org/ws/2"
	defaultMusicBrainzUserAgent       = "NoisePlace/0.1.0 (https://github.com/Paramirqa/NoisePlace)"
	defaultMusicBrainzRequestTimeout  = 10 * time.Second
	defaultMusicBrainzRequestInterval = 1 * time.Second
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	JWTSecret   string

	MusicBrainz MusicBrainzConfig
}

type MusicBrainzConfig struct {
	BaseURL         string
	UserAgent       string
	RequestTimeout  time.Duration
	RequestInterval time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:    envOr("HTTP_ADDR", defaultHTTPAddr),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
		JWTSecret:   strings.TrimSpace(os.Getenv("JWT_SECRET")),

		MusicBrainz: MusicBrainzConfig{
			BaseURL:         envOr("MUSICBRAINZ_BASE_URL", defaultMusicBrainzBaseURL),
			UserAgent:       envOr("MUSICBRAINZ_USER_AGENT", defaultMusicBrainzUserAgent),
			RequestTimeout:  defaultMusicBrainzRequestTimeout,
			RequestInterval: defaultMusicBrainzRequestInterval,
		},
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	if len(cfg.JWTSecret) < 32 {
		return Config{}, fmt.Errorf("JWT_SECRET must contain at least 32 characters")
	}

	var err error

	cfg.MusicBrainz.RequestTimeout, err = durationEnvOr(
		"MUSICBRAINZ_REQUEST_TIMEOUT",
		defaultMusicBrainzRequestTimeout,
	)
	if err != nil {
		return Config{}, err
	}

	cfg.MusicBrainz.RequestInterval, err = durationEnvOr(
		"MUSICBRAINZ_REQUEST_INTERVAL",
		defaultMusicBrainzRequestInterval,
	)
	if err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}

	return fallback
}

func durationEnvOr(key string, fallback time.Duration) (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}

	if duration <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", key)
	}

	return duration, nil
}
