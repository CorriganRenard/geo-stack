# Geo processor

Proof of concept for a geospatial processor. A raw upload is converted once into a range-readable object, stored in object storage, and drawn in the browser. The cluster stores and serves bytes. It does not render a tile on each pan or zoom.

## What this proves

1. The browser asks the API for a presigned PUT and writes the raw file to MinIO (`uploads/{job_id}/{filename}`).
2. A worker claims the Postgres job, runs GDAL and Tippecanoe with no network, and writes the result under `published/{layer_id}/1/`.
3. The map asks for a presigned GET and draws that object with HTTP range reads.

A vector file becomes `layer.pmtiles` (draw) and `layer.parquet` (full attributes). A GeoTIFF becomes `layer.tif`, a Cloud Optimized GeoTIFF. Display output is EPSG:3857. A Shapefile or GeoTIFF with no CRS fails the job.

Accepted inputs: GeoJSON, zipped Shapefile, GeoPackage, GPX, KML, KMZ, CSV with longitude and latitude columns, and GeoTIFF.

## Run the proof

Requirements: Docker, k3d, kubectl, Go 1.25, Node, and [Task](https://taskfile.dev/).

```bash
task up
task web
```

`task web` serves the map at `http://127.0.0.1:5173`. In another terminal, once `task status` shows the API and worker ready:

```bash
task prove
```

`task prove` uploads `examples/blocks.geojson` through the API and waits until the worker publishes it. Choose **blocks** in the panel. The same form accepts any supported file.

`task up` copies `.env.example` to `.env` on first run. Those values are the local MinIO and API credentials. `task down` deletes the cluster and the bucket data.

## What is running

| Piece | Role |
| --- | --- |
| k3d cluster `geo-stack` | One k3s server |
| MinIO | Private `uploads` and `published` buckets, S3 on `http://127.0.0.1:9000` |
| Postgres 16 | Jobs and published layers |
| API | Presign, job list, layer list, on `http://127.0.0.1:8090` |
| Worker | Claims a job and converts it. Image is local (`imagePullPolicy: Never`) |
| Map | Vite + OpenLayers on the host, proxying `/api` to the API |

The MinIO console is `http://127.0.0.1:9001`. This MinIO build returns 501 for `PutBucketCors`, so the server is started with `MINIO_API_CORS_ALLOW_ORIGIN=*` and range reads from the dev server succeed.

Rebuild after a code change:

```bash
task api:load
task worker:load
```

The cluster, catalog, and conversion pipeline are described in [ARCHITECTURE.md](ARCHITECTURE.md).

## Left for later

Sign-in, a range proxy for layers that must not use a presigned URL, and identify or export against the GeoParquet sidecar.

## License

[MIT](LICENSE)
