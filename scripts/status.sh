#!/usr/bin/env bash
set -euo pipefail

echo "context: $(kubectl config current-context 2>/dev/null || echo none)"
kubectl -n geo-stack get pods,svc,job 2>/dev/null || true
echo
echo "MinIO S3      http://127.0.0.1:9000"
echo "MinIO console http://127.0.0.1:9001  (user from .env MINIO_ROOT_USER)"
echo "API health    http://127.0.0.1:8090/healthz"
echo "API ready     http://127.0.0.1:8090/readyz"
echo "API layers    http://127.0.0.1:8090/api/layers"

if curl -fsS --max-time 3 http://127.0.0.1:9000/minio/health/live >/dev/null; then
  echo "minio live: ok"
else
  echo "minio live: not reachable on localhost:9000"
fi

if curl -fsS --max-time 3 http://127.0.0.1:8090/readyz; then
  echo
else
  echo "api ready: not reachable on localhost:8090"
fi
