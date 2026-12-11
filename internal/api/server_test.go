package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cory/geo-stack/internal/catalog"
)

func TestHealthz(t *testing.T) {
	srv := &Server{Objects: &fakeObjects{}, Store: &fakeStore{}, PresignTTL: time.Minute}
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
}

func TestCreateUpload(t *testing.T) {
	objects := &fakeObjects{putURL: "http://127.0.0.1:9000/uploads/key"}
	store := &fakeStore{}
	srv := &Server{Objects: objects, Store: store, PresignTTL: time.Hour}

	req := httptest.NewRequest(http.MethodPost, "/api/uploads", strings.NewReader(`{"filename":"roads.geojson"}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["upload_url"] != objects.putURL || body["job_id"] == "" {
		t.Fatalf("body %#v", body)
	}
	if len(store.jobs) != 1 || store.jobs[0].Filename != "roads.geojson" || store.jobs[0].Status != "queued" {
		t.Fatalf("job %#v", store.jobs)
	}
	if !strings.HasSuffix(objects.putKey, "/roads.geojson") {
		t.Fatalf("key %s", objects.putKey)
	}
}

func TestCreateUploadRejectsEmptyName(t *testing.T) {
	srv := &Server{Objects: &fakeObjects{}, Store: &fakeStore{}, PresignTTL: time.Minute}
	req := httptest.NewRequest(http.MethodPost, "/api/uploads", strings.NewReader(`{"filename":"."}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestLayerAccess(t *testing.T) {
	store := &fakeStore{layers: map[string]catalog.Layer{
		"11111111-1111-4111-8111-111111111111": {
			ID:        "11111111-1111-4111-8111-111111111111",
			Name:      "buildings",
			Format:    "pmtiles",
			ObjectKey: "demo/1/layer.pmtiles",
		},
	}}
	objects := &fakeObjects{getURL: "http://127.0.0.1:9000/published/demo/1/layer.pmtiles?sig=1"}
	srv := &Server{Objects: objects, Store: store, PresignTTL: time.Hour}

	req := httptest.NewRequest(http.MethodGet, "/api/layers/11111111-1111-4111-8111-111111111111/access", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	if objects.getKey != "demo/1/layer.pmtiles" {
		t.Fatalf("key %s", objects.getKey)
	}

	missing := httptest.NewRequest(http.MethodGet, "/api/layers/22222222-2222-4222-8222-222222222222/access", nil)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, missing)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing status %d", rec.Code)
	}
}

func TestReadyIncludesDatabase(t *testing.T) {
	srv := &Server{
		Objects: &fakeObjects{buckets: map[string]bool{"uploads": true, "published": true}},
		Store:   &fakeStore{pingErr: errors.New("down")},
	}
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
}

type fakeObjects struct {
	buckets map[string]bool
	putURL  string
	getURL  string
	putKey  string
	getKey  string
}

func (f *fakeObjects) BucketStatus(context.Context) (map[string]bool, error) {
	return f.buckets, nil
}

func (f *fakeObjects) PresignPut(_ context.Context, key string, _ time.Duration) (string, error) {
	f.putKey = key
	return f.putURL, nil
}

func (f *fakeObjects) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	f.getKey = key
	return f.getURL, nil
}

type fakeStore struct {
	jobs    []catalog.Job
	layers  map[string]catalog.Layer
	pingErr error
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }

func (f *fakeStore) InsertJob(_ context.Context, job catalog.Job) error {
	f.jobs = append(f.jobs, job)
	return nil
}

func (f *fakeStore) ListJobs(context.Context) ([]catalog.Job, error) {
	if f.jobs == nil {
		return []catalog.Job{}, nil
	}
	return f.jobs, nil
}

func (f *fakeStore) ListLayers(context.Context) ([]catalog.Layer, error) {
	layers := []catalog.Layer{}
	for _, layer := range f.layers {
		layers = append(layers, layer)
	}
	return layers, nil
}

func (f *fakeStore) GetLayer(_ context.Context, id string) (catalog.Layer, error) {
	layer, ok := f.layers[id]
	if !ok {
		return catalog.Layer{}, catalog.ErrNotFound
	}
	return layer, nil
}
