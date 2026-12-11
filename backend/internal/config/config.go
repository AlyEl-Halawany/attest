// Package config reads the environment once at start-up and validates it.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is everything the binaries need from the environment.
type Config struct {
	HTTPAddr      string
	MongoURI      string
	MongoDatabase string

	TokenSecret     []byte
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	ShutdownGrace time.Duration
	LogLevel      string
	LogFormat     string

	BlobDir       string
	MaxPhotoBytes int64

	WorkerInterval time.Duration
	WorkerBatch    int

	// AllowedOrigins lists the browser origins permitted by CORS.
	AllowedOrigins []string
}

// Load reads the environment and refuses to start on a value it cannot use.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:        get("ATTEST_HTTP_ADDR", ":8080"),
		MongoURI:        get("ATTEST_MONGO_URI", "mongodb://localhost:27017"),
		MongoDatabase:   get("ATTEST_MONGO_DATABASE", "attest"),
		AccessTokenTTL:  getDuration("ATTEST_ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL: getDuration("ATTEST_REFRESH_TOKEN_TTL", 30*24*time.Hour),
		ShutdownGrace:   getDuration("ATTEST_SHUTDOWN_GRACE", 10*time.Second),
		LogLevel:        get("ATTEST_LOG_LEVEL", "info"),
		LogFormat:       get("ATTEST_LOG_FORMAT", "json"),
		BlobDir:         get("ATTEST_BLOB_DIR", "./.data/blobs"),
		MaxPhotoBytes:   getInt64("ATTEST_MAX_PHOTO_BYTES", 8<<20),
		WorkerInterval:  getDuration("ATTEST_WORKER_INTERVAL", 10*time.Second),
		WorkerBatch:     int(getInt64("ATTEST_WORKER_BATCH", 100)),
		AllowedOrigins:  splitList(os.Getenv("ATTEST_ALLOWED_ORIGINS")),
	}

	secret := os.Getenv("ATTEST_TOKEN_SECRET")
	if len(secret) < 32 {
		return Config{}, fmt.Errorf("ATTEST_TOKEN_SECRET must be at least 32 characters")
	}
	cfg.TokenSecret = []byte(secret)

	if cfg.MongoURI == "" {
		return Config{}, fmt.Errorf("ATTEST_MONGO_URI is required")
	}
	if cfg.MaxPhotoBytes <= 0 {
		return Config{}, fmt.Errorf("ATTEST_MAX_PHOTO_BYTES must be positive")
	}
	return cfg, nil
}

// Logger builds the structured logger described by the configuration.
func (c Config) Logger() *slog.Logger {
	var level slog.Level
	switch strings.ToLower(c.LogLevel) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if strings.EqualFold(c.LogFormat, "text") {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(handler)
}

func splitList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func getInt64(key string, fallback int64) int64 {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
