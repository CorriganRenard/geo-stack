package worker

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/cory/geo-stack/internal/catalog"
	"github.com/cory/geo-stack/internal/config"
	"github.com/cory/geo-stack/internal/convert"
)

// Objects reads uploads and writes published artifacts.
type Objects interface {
	Download(ctx context.Context, key, dest string, maxBytes int64) error
	UploadFile(ctx context.Context, key, path, contentType string) error
}

// Store is the job queue.
type Store interface {
	RequeueStale(ctx context.Context, age time.Duration) (int64, error)
	ClaimJob(ctx context.Context) (catalog.Job, bool, error)
	Publish(ctx context.Context, jobID, token string, layer catalog.Published) error
	FailJob(ctx context.Context, id, token, message string) error
}

// Process downloads one claimed job, converts it, and publishes the layer.
func Process(ctx context.Context, objects Objects, store Store, run convert.Runner, job catalog.Job, cfg config.Worker) error {
	dir, err := os.MkdirTemp(cfg.ScratchDir, "job-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	src := filepath.Join(dir, path.Base(job.Filename))
	if err := objects.Download(ctx, job.ObjectKey, src, cfg.MaxBytes); err != nil {
		return err
	}
	result, err := convert.Run(ctx, run, convert.Input{
		Dir:      dir,
		Path:     src,
		Filename: job.Filename,
		MaxZoom:  cfg.MaxZoom,
	})
	if err != nil {
		return err
	}

	layerID := uuid.NewString()
	drawName := "layer.pmtiles"
	contentType := "application/octet-stream"
	if result.Format == "cog" {
		drawName = "layer.tif"
		contentType = "image/tiff"
	}
	drawKey := layerID + "/1/" + drawName
	if err := objects.UploadFile(ctx, drawKey, result.DrawPath, contentType); err != nil {
		return err
	}
	sidecarKey := ""
	if result.SidecarPath != "" {
		sidecarKey = layerID + "/1/layer.parquet"
		if err := objects.UploadFile(ctx, sidecarKey, result.SidecarPath, "application/vnd.apache.parquet"); err != nil {
			return err
		}
	}

	layer := catalog.Published{
		ID:         layerID,
		Name:       convert.DisplayName(job.Filename),
		Format:     result.Format,
		ObjectKey:  drawKey,
		SidecarKey: sidecarKey,
		MinZoom:    result.MinZoom,
		MaxZoom:    result.MaxZoom,
	}
	if result.Bounds {
		layer.MinLon = &result.MinLon
		layer.MinLat = &result.MinLat
		layer.MaxLon = &result.MaxLon
		layer.MaxLat = &result.MaxLat
	}
	if err := store.Publish(ctx, job.ID, job.ClaimToken, layer); err != nil {
		return err
	}
	return nil
}

// Fail records a conversion error unless the process is shutting down.
func Fail(ctx context.Context, store Store, job catalog.Job, convertErr error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := store.FailJob(context.WithoutCancel(ctx), job.ID, job.ClaimToken, convertErr.Error()); err != nil {
		return fmt.Errorf("%w (recording failure: %v)", convertErr, err)
	}
	return convertErr
}
