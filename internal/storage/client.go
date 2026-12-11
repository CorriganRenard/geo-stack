package storage

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/cory/geo-stack/internal/config"
)

// Client talks to the MinIO S3 API.
// public signs URLs for the browser. mc is the in-cluster endpoint used for health checks.
type Client struct {
	mc        *minio.Client
	public    *minio.Client
	uploads   string
	published string
}

// New builds path-style clients. MinIO on this cluster is not TLS.
func New(cfg config.Config) (*Client, error) {
	mc, err := newClient(cfg.Endpoint, cfg)
	if err != nil {
		return nil, err
	}
	public, err := newClient(cfg.PublicEndpoint, cfg)
	if err != nil {
		return nil, err
	}
	return &Client{
		mc:        mc,
		public:    public,
		uploads:   cfg.UploadsBucket,
		published: cfg.PublishedBucket,
	}, nil
}

func newClient(endpoint string, cfg config.Config) (*minio.Client, error) {
	mc, err := minio.New(endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:       cfg.UseSSL,
		Region:       cfg.Region,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, fmt.Errorf("minio client: %w", err)
	}
	return mc, nil
}

// PresignPut returns a browser-facing PUT URL for an object in the uploads bucket.
func (c *Client) PresignPut(ctx context.Context, key string, expiry time.Duration) (string, error) {
	u, err := c.public.PresignedPutObject(ctx, c.uploads, key, expiry)
	if err != nil {
		return "", fmt.Errorf("presign put: %w", err)
	}
	return u.String(), nil
}

// PresignGet returns a browser-facing GET URL for an object in the published bucket.
func (c *Client) PresignGet(ctx context.Context, key string, expiry time.Duration) (string, error) {
	u, err := c.public.PresignedGetObject(ctx, c.published, key, expiry, nil)
	if err != nil {
		return "", fmt.Errorf("presign get: %w", err)
	}
	return u.String(), nil
}

// Download copies an upload to dest and refuses objects over maxBytes.
func (c *Client) Download(ctx context.Context, key, dest string, maxBytes int64) error {
	obj, err := c.mc.GetObject(ctx, c.uploads, key, minio.GetObjectOptions{})
	if err != nil {
		return fmt.Errorf("download %s: %w", key, err)
	}
	defer obj.Close()

	info, err := obj.Stat()
	if err != nil {
		return fmt.Errorf("upload %s is missing: %w", key, err)
	}
	if info.Size > maxBytes {
		return fmt.Errorf("upload is %d bytes; the limit is %d", info.Size, maxBytes)
	}

	f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	n, err := io.Copy(f, io.LimitReader(obj, maxBytes+1))
	if err != nil {
		return fmt.Errorf("download %s: %w", key, err)
	}
	if n > maxBytes {
		return fmt.Errorf("upload exceeds %d bytes", maxBytes)
	}
	return f.Close()
}

// UploadFile stores a published artifact.
func (c *Client) UploadFile(ctx context.Context, key, path, contentType string) error {
	_, err := c.mc.FPutObject(ctx, c.published, key, path, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return fmt.Errorf("upload %s: %w", key, err)
	}
	return nil
}

// BucketStatus reports whether the upload and published buckets exist.
func (c *Client) BucketStatus(ctx context.Context) (map[string]bool, error) {
	status := map[string]bool{}
	for _, bucket := range []string{c.uploads, c.published} {
		exists, err := c.mc.BucketExists(ctx, bucket)
		if err != nil {
			return nil, fmt.Errorf("bucket %s: %w", bucket, err)
		}
		status[bucket] = exists
	}
	return status, nil
}

// EndpointHost returns the host portion of the S3 endpoint for logs.
func EndpointHost(endpoint string) string {
	if u, err := url.Parse("//" + endpoint); err == nil && u.Host != "" {
		return u.Host
	}
	return endpoint
}
