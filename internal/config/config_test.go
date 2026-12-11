package config

import (
	"testing"
	"time"
)

func TestLoadRequiresEndpointAndKeys(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "")
	t.Setenv("S3_ACCESS_KEY", "key")
	t.Setenv("S3_SECRET_KEY", "secret")
	t.Setenv("DATABASE_URL", "postgres://localhost/geostack")
	if _, err := Load(); err == nil {
		t.Fatal("expected missing S3_ENDPOINT to fail")
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "minio:9000")
	t.Setenv("S3_ACCESS_KEY", "key")
	t.Setenv("S3_SECRET_KEY", "secret")
	t.Setenv("S3_USE_SSL", "")
	t.Setenv("S3_REGION", "")
	t.Setenv("S3_BUCKET_UPLOADS", "")
	t.Setenv("S3_BUCKET_PUBLISHED", "")
	t.Setenv("S3_PUBLIC_ENDPOINT", "")
	t.Setenv("PRESIGN_TTL", "")
	t.Setenv("API_ADDR", "")
	t.Setenv("DATABASE_URL", "postgres://localhost/geostack")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8080" || cfg.Region != "us-east-1" || cfg.UseSSL {
		t.Fatalf("defaults: %+v", cfg)
	}
	if cfg.UploadsBucket != "uploads" || cfg.PublishedBucket != "published" {
		t.Fatalf("buckets: %+v", cfg)
	}
	if cfg.PublicEndpoint != "127.0.0.1:9000" || cfg.PresignTTL != 60*time.Minute {
		t.Fatalf("presign: %+v", cfg)
	}
}
