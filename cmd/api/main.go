package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/cory/geo-stack/internal/api"
	"github.com/cory/geo-stack/internal/catalog"
	"github.com/cory/geo-stack/internal/config"
	"github.com/cory/geo-stack/internal/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	objects, err := storage.New(cfg)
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

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: (&api.Server{
			Objects:    objects,
			Store:      db,
			PresignTTL: cfg.PresignTTL,
		}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shut); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("api listening on %s (s3 %s)", cfg.Addr, storage.EndpointHost(cfg.Endpoint))
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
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
