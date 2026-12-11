# Architecture

The cluster stores uploads, converts them once, and lets a browser draw the result. Nothing in the cluster renders a tile on request.

The local stand-in for S3 is MinIO on k3d. The same keys, catalog, and presign flow work against real S3 by changing the endpoint and credentials.

## Pieces

| Piece | Process | Responsibility |
| --- | --- | --- |
| Object storage | MinIO | Private `uploads` and `published` buckets |
| Catalog | Postgres 16 | Jobs and published layers |
| API | Go, `cmd/api` | Presign uploads, list jobs and layers, presign reads |
| Worker | Go, `cmd/worker`, plus GDAL and Tippecanoe | Claim a job, convert the file, publish the artifacts |
| Map | Vite, TypeScript, OpenLayers | Runs on the host, not in the cluster |

The API never holds file bytes. The browser PUTs the upload to a presigned URL. The worker reads that object, writes the published artifacts, and inserts the layer row. The browser then GETs the draw artifact with another presigned URL.

## Decisions

- Published keys are immutable: `published/{layer_id}/{version}/…`. This repo always writes version `1` because each conversion creates a new layer id.
- Display artifacts are EPSG:3857. The map view is EPSG:3857.
- A vector layer keeps two objects: `layer.pmtiles` for drawing and `layer.parquet` (GeoParquet) for later identify and export. A raster keeps `layer.tif`, a Cloud Optimized GeoTIFF.
- Public layers use a presigned GET of about 60 minutes. Private layers, when they exist, should stream through a Go range proxy instead of a URL the browser can keep.
- The worker is its own container. It is not a goroutine in the API.
- The queue is Postgres: `SELECT … FOR UPDATE SKIP LOCKED`, plus a claim token so a crashed worker cannot finish someone else's job.
- A shapefile or GeoTIFF with no CRS fails the job. KML, KMZ, GPX, GeoJSON, and CSV longitude/latitude are treated as WGS84.
- Untrusted conversion has a size cap (256 MiB), a timeout (10 minutes), a memory limit (2 GiB), and no network. The child process is `unshare --user --map-root-user --net`. `PROJ_NETWORK=OFF` is set as well. Leave `allowPrivilegeEscalation` at the default and drop all capabilities; setting `allowPrivilegeEscalation: false` blocks the user namespace.
- Formats this worker accepts: GeoJSON (`.geojson`, `.json`), zipped Shapefile (one `.shp` and a non-empty `.prj`), GeoPackage, GPX, KML, KMZ, CSV with `longitude`/`latitude`, `lon`/`lat`, `lng`/`lat`, `long`/`lat`, or `x`/`y`, and GeoTIFF. DXF, NetCDF, GRIB, LAS, OBJ, IFC, and OGC API Features are out of scope.

## Object layout

Upload key, written by the API when it creates the job:

```text
uploads/{job_id}/{filename}
```

Published keys, written by the worker:

```text
published/{layer_id}/1/layer.pmtiles
published/{layer_id}/1/layer.parquet
published/{layer_id}/1/layer.tif
```

The layer row's `object_key` is the draw object (`layer.pmtiles` or `layer.tif`). `sidecar_key` is the parquet, or null for a raster. The viewer chooses a renderer from the key suffix, so the suffix has to stay `.pmtiles` or `.tif`. Query strings on a presigned URL are ignored for that check.

## Catalog

`internal/catalog/schema.sql` is embedded and applied on startup. Statements are idempotent (`IF NOT EXISTS`), so the API and the worker can both migrate.

Job status moves `queued` → `running` → `published` or `failed`. A `running` row whose `updated_at` is older than the convert timeout plus one minute is put back on the queue. `claim_token` is set when the job is claimed and must match on publish or fail.

```sql
jobs (
  id uuid primary key,
  filename text,
  object_key text,          -- uploads key, not returned by the list API
  status text,              -- queued | running | published | failed
  error text,
  claim_token uuid,
  created_at timestamptz,
  updated_at timestamptz
)

layers (
  id uuid primary key,
  name text,                -- filename without the suffix
  format text,              -- pmtiles | cog
  object_key text,          -- published draw key
  sidecar_key text,         -- published parquet, or null
  min_zoom int, max_zoom int,
  min_lon double precision, min_lat double precision,
  max_lon double precision, max_lat double precision,
  created_at timestamptz
)
```

Claim one job inside a transaction:

```sql
SELECT id, filename, object_key
FROM jobs
WHERE status = 'queued'
ORDER BY created_at
FOR UPDATE SKIP LOCKED
LIMIT 1;
```

Then set `status = 'running'` and `claim_token = gen_random_uuid()`.

## API

Module `github.com/cory/geo-stack`. Go 1.25. Listen address `API_ADDR` (`:8080` in the cluster). Presign TTL `PRESIGN_TTL` (`60m`).

Two MinIO clients share the API user. The in-cluster client talks to `S3_ENDPOINT` for health, download, and upload. The presign client talks to `S3_PUBLIC_ENDPOINT` so the signature host is the address the browser can reach. Both use path-style lookup and region `us-east-1` (set the region or presign tries a bucket-location lookup).

| Method | Path | Body / result |
| --- | --- | --- |
| GET | `/healthz` | `ok` |
| GET | `/readyz` | `{"uploads":true,"published":true,"database":true}` |
| POST | `/api/uploads` | `{"filename"}` → `job_id`, `upload_url`, `expires_at`. Inserts a `queued` job, then presigns PUT. |
| GET | `/api/jobs` | Newest 50. `id`, `filename`, `status`, `error`, `created_at`. |
| GET | `/api/layers` | `id`, `name`, `format`, `min_zoom`, `max_zoom`, ordered by name. |
| GET | `/api/layers/{id}/access` | `url`, `expires_at`. 404 for a bad id or a missing layer. |

Filenames are the base name only. Empty, `.`, `..`, control characters, and names longer than 200 characters are rejected.

The API image is `geo-stack-api:dev`, `imagePullPolicy: Never`, user 65532, read-only root filesystem. Build with `docker build -t geo-stack-api:dev .` from the repo root (the Dockerfile builds only `./cmd/api`).

## Worker

`cmd/worker` polls every `POLL_INTERVAL` (`2s`). For each claimed job it downloads the upload into `SCRATCH_DIR` (an `emptyDir` at `/tmp`, 2 GiB), runs `internal/convert`, uploads the artifacts, and inserts the layer in the same transaction that marks the job `published`.

Vector path:

1. Shapefile zips are unpacked in Go. One `.shp`, a non-empty `.prj`, no `..` entries, at most 32 entries, at most 1 GiB uncompressed.
2. CSV headers are checked for an explicit coordinate pair before GDAL sees the file.
3. `ogr2ogr` writes GeoJSONSeq in EPSG:4326 (`-lco RS=NO`, dates mapped to strings). GDAL 3.11 rejects `-a_srs` and `-t_srs` together. CSV uses `-a_srs EPSG:4326` only. Every other vector uses `-t_srs EPSG:4326`.
4. `ogr2ogr -f Parquet -t_srs EPSG:3857` writes the sidecar. That driver exists in the OSGeo **full** image. The `ubuntu-small` tag does not include Parquet.
5. Tippecanoe 2.79.0 writes the PMTiles archive, zoom 0 through `MAX_ZOOM` (14), with `--drop-densest-as-needed`.

Raster path: reject a GeoTIFF whose `gdalinfo` JSON has an empty CRS, `gdalwarp -t_srs EPSG:3857`, then `gdal_translate -of COG`.

The worker image is `Dockerfile.worker`. The Go binary is static. Tippecanoe is compiled on Ubuntu 24.04 and copied in. The runtime base is:

```text
ghcr.io/osgeo/gdal:ubuntu-full-3.11.4
```

Pin that digest in the Dockerfile. The image is about 1.2 GB. Import it into k3d the same way as the API (`imagePullPolicy: Never`). k3d cannot import the Chainguard multi-arch images; let k3s pull those by digest.

Conversion environment, set on the child only (do not pass the database URL or S3 keys into it):

```text
PROJ_NETWORK=OFF
GDAL_DISABLE_READDIR_ON_OPEN=EMPTY_DIR
GDAL_HTTP_TIMEOUT=1
CPL_VSIL_CURL_ALLOWED_EXTENSIONS=none
```

Pod limits: 2 CPU, 2 GiB memory. A NetworkPolicy allows egress only to Postgres `:5432`, MinIO `:9000`, and cluster DNS. Flannel in default k3d does not enforce NetworkPolicy; the `unshare` net namespace is what actually blocks egress.

## Map

`web/` is a Vite 7 app. Dependencies: `ol` and `ol-pmtiles`. The dev server binds `127.0.0.1:5173` and proxies `/api` to `http://127.0.0.1:8090`. It stays on the host so the file watcher is not inside the cluster.

The basemap is OpenStreetMap. Clicking a layer calls `/api/layers/{id}/access` and dynamic-imports either the PMTiles path or the GeoTIFF path. PMTiles vector tiles use a blue stroke and fill. The archive header's lon/lat box is also drawn, and the view fits that box (max camera zoom 16, not the archive's own max zoom). A COG uses `ol/source/GeoTIFF` on a WebGL tile layer. `source.getView()` returns a promise in this OpenLayers version.

The panel polls `/api/layers` and `/api/jobs` every 4 seconds. An upload is `POST /api/uploads` followed by `PUT` of the file to `upload_url`. `?url=` still opens an archive directly.

## Cluster

One k3d server, cluster name `geo-stack`, namespace `geo-stack`, Traefik disabled. Host ports are published on `server:0`:

| Host | In cluster | Service |
| --- | --- | --- |
| 9000 | 9000 | MinIO S3 |
| 9001 | 9001 | MinIO console |
| 8090 | 8080 | API |

8080 on the host was already taken, so the API is published on 8090. The Service port inside the cluster stays 8080.

Kubelet's default eviction taints a node when the host disk is under 10% free. This dev cluster sets `--kubelet-arg=eviction-hard=nodefs.available<1%,imagefs.available<1%`. Keep the quotes; the `<` has to survive YAML.

MinIO is the Chainguard image, digest-pinned, because Docker Hub and Quay no longer allow anonymous pulls of `minio/minio`. It runs as uid 65532. `PutBucketCors` returns 501 on this release, so CORS is `MINIO_API_CORS_ALLOW_ORIGIN=*` on the server. The XML files under `deploy/kubernetes/minio/cors-*.xml` are the bucket policy for an S3 API that implements `PutBucketCors`. The init job does not apply them.

The init job uses the Chainguard `minio-client` image (it has a shell). It creates `uploads` and `published`, turns anonymous access off, and creates user `geostack-api` with policy `geostack-api` (Get/Put/Delete, multipart, ListBucket, GetBucketLocation on both buckets). `MC_CONFIG_DIR=/tmp/mc` because the image user's home is not writable. Jobs are immutable: delete `job/minio-init` before `kubectl apply` if the spec changed.

Postgres is `postgres:16-alpine`, `PGDATA=/var/lib/postgresql/data/pgdata`, `fsGroup: 999`, a 2 Gi PVC. MinIO data is a 10 Gi PVC. `task down` deletes the cluster and those volumes.

Secrets, created by `scripts/up.sh` from `.env` (gitignored, copied from `.env.example` on first run):

| Secret | Keys |
| --- | --- |
| `minio-root` | `MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD` |
| `s3-api` | `S3_ACCESS_KEY`, `S3_SECRET_KEY` |
| `postgres-auth` | `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` |
| `api-db` | `DATABASE_URL` |

`DATABASE_URL` is `postgres://USER:URLENCODED_PASSWORD@postgres.geo-stack.svc.cluster.local:5432/DB?sslmode=disable`. URL-encode the password. ConfigMap `api-config` holds the non-secret S3 settings and is shared by the API and the worker.

```text
S3_ENDPOINT=minio.geo-stack.svc.cluster.local:9000
S3_PUBLIC_ENDPOINT=127.0.0.1:9000
S3_USE_SSL=false
S3_REGION=us-east-1
S3_BUCKET_UPLOADS=uploads
S3_BUCKET_PUBLISHED=published
```

## Files

```text
cmd/api/                         HTTP process
cmd/worker/                      conversion process
internal/api/                    routes and filename checks
internal/catalog/                schema and queries
internal/convert/                GDAL and Tippecanoe pipeline
internal/config/                 environment
internal/storage/                MinIO client, presign, download, upload
internal/worker/                 claim, convert, publish
deploy/k3d/cluster.yaml
deploy/kubernetes/               namespace, MinIO, Postgres, API, worker
web/                             viewer
Dockerfile                       API image
Dockerfile.worker                GDAL + Tippecanoe + worker
scripts/up.sh scripts/down.sh
scripts/api-load.sh scripts/worker-load.sh
.env.example
```

`web/` is the only Node project. The API image build context excludes `web/`, `deploy/`, `scripts/`, and `.env` via `.dockerignore`. Leave it that way or the API build context picks up `web/node_modules`.

Bring-up order in `scripts/up.sh`:

1. Create or start the k3d cluster and switch the kubeconfig context.
2. Apply the namespace, then the four secrets.
3. Delete `job/minio-init` and `kubectl apply -k`.
4. Wait for MinIO, Postgres, and the init job.
5. Build and `k3d image import` the API, delete its pod, wait for rollout.
6. Do the same for the worker.

Day to day: `task up`, `task status`, `task web`, `task down`. After a code change, `task api:load` or `task worker:load`.

## Not built yet

Auth is a single local user. There is no session-scoped range proxy. Identify and export against the GeoParquet sidecar are not wired to the map. Deck.gl, 3D, and OGC API Features are deferred.
