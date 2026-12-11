# geo-stack

Cloud-native geospatial stack. Raw uploads are normalized once into range-readable objects. Browsers draw them. Nothing in this cluster renders a tile on request.

This repo runs that storage plane on a local [k3d](https://k3d.io/) cluster with MinIO standing in for S3.

## What runs

| Piece | Where |
| --- | --- |
| Kubernetes | k3d cluster `geo-stack` (one k3s server) |
| Object storage | MinIO in namespace `geo-stack` (Chainguard image; Docker Hub and Quay no longer allow anonymous pulls) |
| `uploads` | Private bucket for raw files |
| `published` | Private bucket for normalized artifacts |
| API | Go process that checks both buckets (`/healthz`, `/readyz`) |

Host ports:

- MinIO S3 API: `http://127.0.0.1:9000`
- MinIO console: `http://127.0.0.1:9001`
- API: `http://127.0.0.1:8090` (host port 8090; the Service port inside the cluster is 8080)

Buckets stay private. Browser reads will use presigned URLs for layers that can tolerate a leaked link until it expires, and a Go range proxy for layers that must die with the session.

This MinIO release returns 501 for `PutBucketCors`. The server is started with `MINIO_API_CORS_ALLOW_ORIGIN=*` so browser preflight from the Vite dev server succeeds, including `Range` reads. `deploy/kubernetes/minio/cors-*.xml` is the per-bucket policy to apply on an S3 API that implements bucket CORS: `published` allows `GET` and `HEAD`; `uploads` also allows `PUT` and `POST`; both expose `ETag`, `Content-Range`, `Accept-Ranges`, and `Content-Length`.

Published keys are immutable: `published/{layer_id}/{version}/…`. Display artifacts are EPSG:3857. Each vector layer will keep a PMTiles archive for drawing and a GeoParquet sidecar for identify and export.

## Requirements

Docker, k3d, kubectl, Go 1.25, and [Task](https://taskfile.dev/).

## Start and stop

```bash
task up
task status
task down
```

`task up` copies `.env.example` to `.env` the first time. Those values are the root login and the API access key for this cluster only. `task down` deletes the cluster volume with the buckets.

Rebuild the API after a code change:

```bash
task api:load
```

The API image is built locally and imported into k3d (`imagePullPolicy: Never`). It is not pulled from a registry.

## Layout

```
cmd/api/                 health checks against MinIO
internal/config/         environment
internal/storage/        MinIO client
deploy/k3d/cluster.yaml  cluster and host ports
deploy/kubernetes/       namespace, MinIO, init job, API
```

The init job creates the two buckets, sets CORS, and attaches an access policy to the API user. The API does not use the MinIO root account.

## Not in this slice

Vite, MapLibre, the conversion worker (GDAL / Tippecanoe), auth, and presigned URL routes. Phase 1 of the map is a static PMTiles object in `published` drawn by MapLibre through range requests. The conversion worker is a separate image, not a goroutine in the API.
