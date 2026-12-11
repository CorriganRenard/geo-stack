package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/cory/geo-stack/internal/catalog"
)

// Objects presigns MinIO URLs and reports bucket health.
type Objects interface {
	BucketStatus(context.Context) (map[string]bool, error)
	PresignPut(context.Context, string, time.Duration) (string, error)
	PresignGet(context.Context, string, time.Duration) (string, error)
}

// Store is the catalog the handlers need.
type Store interface {
	Ping(context.Context) error
	InsertJob(context.Context, catalog.Job) error
	ListJobs(context.Context) ([]catalog.Job, error)
	ListLayers(context.Context) ([]catalog.Layer, error)
	GetLayer(context.Context, string) (catalog.Layer, error)
}

// Server is the HTTP API.
type Server struct {
	Objects    Objects
	Store      Store
	PresignTTL time.Duration
}

// Handler routes the catalog and health endpoints.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("POST /api/uploads", s.createUpload)
	mux.HandleFunc("GET /api/jobs", s.listJobs)
	mux.HandleFunc("GET /api/layers", s.listLayers)
	mux.HandleFunc("GET /api/layers/{id}/access", s.layerAccess)
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	status := map[string]bool{}
	buckets, err := s.Objects.BucketStatus(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	ready := true
	for name, exists := range buckets {
		status[name] = exists
		if !exists {
			ready = false
		}
	}
	if err := s.Store.Ping(ctx); err != nil {
		status["database"] = false
		ready = false
	} else {
		status["database"] = true
	}
	writeJSON(w, readyStatus(ready), status)
}

func (s *Server) createUpload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Filename string `json:"filename"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	name, err := SafeName(body.Filename)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	id := uuid.New()
	key := id.String() + "/" + name
	job := catalog.Job{
		ID:        id.String(),
		Filename:  name,
		ObjectKey: key,
		Status:    "queued",
	}
	if err := s.Store.InsertJob(r.Context(), job); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	uploadURL, err := s.Objects.PresignPut(r.Context(), key, s.PresignTTL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"job_id":     job.ID,
		"upload_url": uploadURL,
		"expires_at": time.Now().Add(s.PresignTTL).UTC().Format(time.RFC3339),
	})
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.Store.ListJobs(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func (s *Server) listLayers(w http.ResponseWriter, r *http.Request) {
	layers, err := s.Store.ListLayers(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, layers)
}

func (s *Server) layerAccess(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "layer not found", http.StatusNotFound)
		return
	}
	layer, err := s.Store.GetLayer(r.Context(), id)
	if errors.Is(err, catalog.ErrNotFound) {
		http.Error(w, "layer not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	url, err := s.Objects.PresignGet(r.Context(), layer.ObjectKey, s.PresignTTL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"url":        url,
		"expires_at": time.Now().Add(s.PresignTTL).UTC().Format(time.RFC3339),
	})
}

func readyStatus(ready bool) int {
	if ready {
		return http.StatusOK
	}
	return http.StatusServiceUnavailable
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
