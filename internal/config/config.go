package config

import (
	"fmt"
	"os"
	"time"
)

// Config is the process environment for the API.
type Config struct {
	Addr            string
	Endpoint        string
	Region          string
	AccessKey       string
	SecretKey       string
	UseSSL          bool
	UploadsBucket   string
	PublishedBucket string
	PublicEndpoint  string
	DatabaseURL     string
	PresignTTL      time.Duration
}

// Load reads required S3 settings from the environment.
func Load() (Config, error) {
	useSSL, err := boolEnv("S3_USE_SSL", false)
	if err != nil {
		return Config{}, err
	}
	presignTTL, err := time.ParseDuration(envDefault("PRESIGN_TTL", "60m"))
	if err != nil {
		return Config{}, fmt.Errorf("PRESIGN_TTL: %w", err)
	}
	cfg := Config{
		Addr:            envDefault("API_ADDR", ":8080"),
		Endpoint:        os.Getenv("S3_ENDPOINT"),
		Region:          envDefault("S3_REGION", "us-east-1"),
		AccessKey:       os.Getenv("S3_ACCESS_KEY"),
		SecretKey:       os.Getenv("S3_SECRET_KEY"),
		UseSSL:          useSSL,
		UploadsBucket:   envDefault("S3_BUCKET_UPLOADS", "uploads"),
		PublishedBucket: envDefault("S3_BUCKET_PUBLISHED", "published"),
		PublicEndpoint:  envDefault("S3_PUBLIC_ENDPOINT", "127.0.0.1:9000"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		PresignTTL:      presignTTL,
	}
	for key, value := range map[string]string{
		"S3_ENDPOINT":   cfg.Endpoint,
		"S3_ACCESS_KEY": cfg.AccessKey,
		"S3_SECRET_KEY": cfg.SecretKey,
		"DATABASE_URL":  cfg.DatabaseURL,
	} {
		if value == "" {
			return Config{}, fmt.Errorf("%s is required", key)
		}
	}
	return cfg, nil
}

// Worker is the conversion process environment.
type Worker struct {
	Config
	PollInterval   time.Duration
	ConvertTimeout time.Duration
	MaxBytes       int64
	MaxZoom        int
	ScratchDir     string
}

// LoadWorker reads API settings plus conversion limits.
func LoadWorker() (Worker, error) {
	cfg, err := Load()
	if err != nil {
		return Worker{}, err
	}
	poll, err := time.ParseDuration(envDefault("POLL_INTERVAL", "2s"))
	if err != nil {
		return Worker{}, fmt.Errorf("POLL_INTERVAL: %w", err)
	}
	timeout, err := time.ParseDuration(envDefault("CONVERT_TIMEOUT", "10m"))
	if err != nil {
		return Worker{}, fmt.Errorf("CONVERT_TIMEOUT: %w", err)
	}
	maxBytes, err := int64Env("MAX_UPLOAD_BYTES", 256<<20)
	if err != nil {
		return Worker{}, err
	}
	maxZoom, err := intEnv("MAX_ZOOM", 14)
	if err != nil {
		return Worker{}, err
	}
	if maxZoom < 0 || maxZoom > 22 {
		return Worker{}, fmt.Errorf("MAX_ZOOM must be from 0 to 22")
	}
	if maxBytes < 1 {
		return Worker{}, fmt.Errorf("MAX_UPLOAD_BYTES must be positive")
	}
	return Worker{
		Config:         cfg,
		PollInterval:   poll,
		ConvertTimeout: timeout,
		MaxBytes:       maxBytes,
		MaxZoom:        maxZoom,
		ScratchDir:     envDefault("SCRATCH_DIR", os.TempDir()),
	}, nil
}

func int64Env(key string, fallback int64) (int64, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := parseInt(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}

func intEnv(key string, fallback int) (int, error) {
	n, err := int64Env(key, int64(fallback))
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func parseInt(v string) (int64, error) {
	var n int64
	for _, r := range v {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not an integer")
		}
		n = n*10 + int64(r-'0')
	}
	if v == "" {
		return 0, fmt.Errorf("not an integer")
	}
	return n, nil
}

func envDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func boolEnv(key string, fallback bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	switch v {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false", key)
	}
}
