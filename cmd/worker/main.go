package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/cory/geo-stack/internal/catalog"
	"github.com/cory/geo-stack/internal/config"
	"github.com/cory/geo-stack/internal/convert"
	"github.com/cory/geo-stack/internal/storage"
	"github.com/cory/geo-stack/internal/worker"
)

func main() {
	cfg, err := config.LoadWorker()
	if err != nil {
		log.Fatal(err)
	}
	objects, err := storage.New(cfg.Config)
	if err != nil {
		log.Fatal(err)
	}

	startCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	db, err := connectCatalog(startCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Printf("worker polling every %s (limit %d bytes, zoom %d)", cfg.PollInterval, cfg.MaxBytes, cfg.MaxZoom)
	for {
		if err := runOnce(ctx, objects, db, cfg); err != nil && ctx.Err() == nil {
			log.Printf("worker: %v", err)
		}
		if ctx.Err() != nil {
			return
		}
		timer := time.NewTimer(cfg.PollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func runOnce(ctx context.Context, objects *storage.Client, db *catalog.Catalog, cfg config.Worker) error {
	if n, err := db.RequeueStale(ctx, cfg.ConvertTimeout+time.Minute); err != nil {
		return err
	} else if n > 0 {
		log.Printf("requeued %d stalled jobs", n)
	}

	job, ok, err := db.ClaimJob(ctx)
	if err != nil || !ok {
		return err
	}
	log.Printf("converting %s (%s)", job.Filename, job.ID)

	convertCtx, cancel := context.WithTimeout(ctx, cfg.ConvertTimeout)
	defer cancel()
	err = worker.Process(convertCtx, objects, db, convert.Local{}, job, cfg)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ferr := worker.Fail(ctx, db, job, err); ferr != nil {
			log.Printf("job %s failed: %v", job.ID, ferr)
		}
		return nil
	}
	log.Printf("published %s", job.Filename)
	return nil
}

func connectCatalog(ctx context.Context, databaseURL string) (*catalog.Catalog, error) {
	var last error
	for {
		db, err := catalog.Open(ctx, databaseURL)
		if err == nil {
			if err = db.Migrate(ctx); err == nil {
				return db, nil
			}
			db.Close()
		}
		last = err
		select {
		case <-ctx.Done():
			if last != nil {
				return nil, last
			}
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
