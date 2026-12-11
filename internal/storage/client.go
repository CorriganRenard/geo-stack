package storage

import (
	"context"
	"fmt"
	"net/url"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/cory/geo-stack/internal/config"
)

// Client talks to the MinIO S3 API.
type Client struct {
	mc        *minio.Client
	uploads   string
	published string
}

// New builds a path-style client. MinIO on this cluster is not TLS.
func New(cfg config.Config) (*Client, error) {
	mc, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:       cfg.UseSSL,
		Region:       cfg.Region,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, fmt.Errorf("minio client: %w", err)
	}
	return &Client{mc: mc, uploads: cfg.UploadsBucket, published: cfg.PublishedBucket}, nil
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
