package config

import (
	"fmt"
	"os"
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
}

// Load reads required S3 settings from the environment.
func Load() (Config, error) {
	useSSL, err := boolEnv("S3_USE_SSL", false)
	if err != nil {
		return Config{}, err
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
	}
	for key, value := range map[string]string{
		"S3_ENDPOINT":   cfg.Endpoint,
		"S3_ACCESS_KEY": cfg.AccessKey,
		"S3_SECRET_KEY": cfg.SecretKey,
	} {
		if value == "" {
			return Config{}, fmt.Errorf("%s is required", key)
		}
	}
	return cfg, nil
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
