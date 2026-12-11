package catalog

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schemaFS embed.FS

// ErrNotFound is returned when a layer id is absent.
var ErrNotFound = errors.New("layer not found")

// Job is one upload. The worker claims it, then marks it published or failed.
type Job struct {
	ID         string    `json:"id"`
	Filename   string    `json:"filename"`
	ObjectKey  string    `json:"-"`
	Status     string    `json:"status"`
	Error      *string   `json:"error"`
	ClaimToken string    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
}

// Published is a layer row written when a conversion finishes.
type Published struct {
	ID         string
	Name       string
	Format     string
	ObjectKey  string
	SidecarKey string
	MinZoom    *int
	MaxZoom    *int
	MinLon     *float64
	MinLat     *float64
	MaxLon     *float64
	MaxLat     *float64
}

// Layer is a published archive the viewer can open.
type Layer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Format    string `json:"format"`
	ObjectKey string `json:"-"`
	MinZoom   *int   `json:"min_zoom"`
	MaxZoom   *int   `json:"max_zoom"`
}

// Catalog is the Postgres store for jobs and layers.
type Catalog struct {
	pool *pgxpool.Pool
}

// Open connects to Postgres.
func Open(ctx context.Context, databaseURL string) (*Catalog, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	return &Catalog{pool: pool}, nil
}

// Close releases the pool.
func (c *Catalog) Close() {
	c.pool.Close()
}

// Migrate applies the embedded schema.
func (c *Catalog) Migrate(ctx context.Context) error {
	sql, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return err
	}
	if _, err := c.pool.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

// Ping checks the database.
func (c *Catalog) Ping(ctx context.Context) error {
	return c.pool.Ping(ctx)
}

// InsertJob records a queued upload.
func (c *Catalog) InsertJob(ctx context.Context, job Job) error {
	_, err := c.pool.Exec(ctx, `
		INSERT INTO jobs (id, filename, object_key, status)
		VALUES ($1, $2, $3, $4)
	`, job.ID, job.Filename, job.ObjectKey, job.Status)
	if err != nil {
		return fmt.Errorf("insert job: %w", err)
	}
	return nil
}

// ListJobs returns the newest jobs first.
func (c *Catalog) ListJobs(ctx context.Context) ([]Job, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT id::text, filename, status, error, created_at
		FROM jobs
		ORDER BY created_at DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	jobs := []Job{}
	for rows.Next() {
		var job Job
		if err := rows.Scan(&job.ID, &job.Filename, &job.Status, &job.Error, &job.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan job: %w", err)
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return jobs, nil
}

// RequeueStale returns crashed conversions to the queue.
func (c *Catalog) RequeueStale(ctx context.Context, age time.Duration) (int64, error) {
	tag, err := c.pool.Exec(ctx, `
		UPDATE jobs
		SET status = 'queued', claim_token = NULL, error = NULL, updated_at = now()
		WHERE status = 'running'
		  AND updated_at < now() - make_interval(secs => $1)
	`, age.Seconds())
	if err != nil {
		return 0, fmt.Errorf("requeue jobs: %w", err)
	}
	return tag.RowsAffected(), nil
}

// ClaimJob marks one queued job running and returns it.
// The claim token must be presented to publish or fail that job.
func (c *Catalog) ClaimJob(ctx context.Context) (Job, bool, error) {
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return Job{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var job Job
	err = tx.QueryRow(ctx, `
		SELECT id::text, filename, object_key
		FROM jobs
		WHERE status = 'queued'
		ORDER BY created_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`).Scan(&job.ID, &job.Filename, &job.ObjectKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, fmt.Errorf("claim job: %w", err)
	}

	if err := tx.QueryRow(ctx, `
		UPDATE jobs
		SET status = 'running', claim_token = gen_random_uuid(), updated_at = now()
		WHERE id = $1
		RETURNING claim_token::text
	`, job.ID).Scan(&job.ClaimToken); err != nil {
		return Job{}, false, fmt.Errorf("mark job running: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Job{}, false, err
	}
	job.Status = "running"
	return job, true, nil
}

// Publish stores the layer and marks the claimed job published.
func (c *Catalog) Publish(ctx context.Context, jobID, token string, layer Published) error {
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var sidecar *string
	if layer.SidecarKey != "" {
		sidecar = &layer.SidecarKey
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO layers (
			id, name, format, object_key, sidecar_key,
			min_zoom, max_zoom, min_lon, min_lat, max_lon, max_lat
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, layer.ID, layer.Name, layer.Format, layer.ObjectKey, sidecar,
		layer.MinZoom, layer.MaxZoom, layer.MinLon, layer.MinLat, layer.MaxLon, layer.MaxLat); err != nil {
		return fmt.Errorf("insert layer: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE jobs
		SET status = 'published', error = NULL, claim_token = NULL, updated_at = now()
		WHERE id = $1 AND claim_token = $2 AND status = 'running'
	`, jobID, token)
	if err != nil {
		return fmt.Errorf("finish job: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("job %s is no longer claimed", jobID)
	}
	return tx.Commit(ctx)
}

// FailJob records a conversion error while the claim is still held.
func (c *Catalog) FailJob(ctx context.Context, id, token, message string) error {
	message = trimMessage(message)
	tag, err := c.pool.Exec(ctx, `
		UPDATE jobs
		SET status = 'failed', error = $3, claim_token = NULL, updated_at = now()
		WHERE id = $1 AND claim_token = $2 AND status = 'running'
	`, id, token, message)
	if err != nil {
		return fmt.Errorf("fail job: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("job %s is no longer claimed", id)
	}
	return nil
}

func trimMessage(message string) string {
	message = strings.TrimSpace(message)
	if len(message) > 500 {
		return message[:500]
	}
	return message
}

// ListLayers returns published layers in name order.
func (c *Catalog) ListLayers(ctx context.Context) ([]Layer, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT id::text, name, format, object_key, min_zoom, max_zoom
		FROM layers
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("list layers: %w", err)
	}
	defer rows.Close()

	layers := []Layer{}
	for rows.Next() {
		layer, err := scanLayer(rows)
		if err != nil {
			return nil, err
		}
		layers = append(layers, layer)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return layers, nil
}

// GetLayer returns one layer, including its object key.
func (c *Catalog) GetLayer(ctx context.Context, id string) (Layer, error) {
	row := c.pool.QueryRow(ctx, `
		SELECT id::text, name, format, object_key, min_zoom, max_zoom
		FROM layers
		WHERE id = $1
	`, id)
	layer, err := scanLayer(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Layer{}, ErrNotFound
	}
	if err != nil {
		return Layer{}, fmt.Errorf("get layer: %w", err)
	}
	return layer, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanLayer(row scanner) (Layer, error) {
	var layer Layer
	if err := row.Scan(&layer.ID, &layer.Name, &layer.Format, &layer.ObjectKey, &layer.MinZoom, &layer.MaxZoom); err != nil {
		return Layer{}, err
	}
	return layer, nil
}
