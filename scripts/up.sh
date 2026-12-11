#!/usr/bin/env bash
# Start k3d, MinIO, bucket init, and the API.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

if [[ ! -f .env ]]; then
  cp .env.example .env
  echo "wrote .env from .env.example"
fi

set -a
# shellcheck disable=SC1091
source .env
set +a

: "${MINIO_ROOT_USER:?MINIO_ROOT_USER is required}"
: "${MINIO_ROOT_PASSWORD:?MINIO_ROOT_PASSWORD is required}"
: "${S3_ACCESS_KEY:?S3_ACCESS_KEY is required}"
: "${S3_SECRET_KEY:?S3_SECRET_KEY is required}"

if k3d cluster list | awk 'NR > 1 { print $1 }' | grep -qx 'geo-stack'; then
  k3d cluster start geo-stack
else
  k3d cluster create --config deploy/k3d/cluster.yaml
fi

k3d kubeconfig merge geo-stack --kubeconfig-switch-context >/dev/null

kubectl apply -f deploy/kubernetes/namespace.yaml

kubectl -n geo-stack create secret generic minio-root \
  --from-literal=MINIO_ROOT_USER="$MINIO_ROOT_USER" \
  --from-literal=MINIO_ROOT_PASSWORD="$MINIO_ROOT_PASSWORD" \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl -n geo-stack create secret generic s3-api \
  --from-literal=S3_ACCESS_KEY="$S3_ACCESS_KEY" \
  --from-literal=S3_SECRET_KEY="$S3_SECRET_KEY" \
  --dry-run=client -o yaml | kubectl apply -f -

# Jobs do not rerun when their spec is unchanged. Delete so bucket setup is fresh.
kubectl -n geo-stack delete job minio-init --ignore-not-found
kubectl apply -k deploy/kubernetes

kubectl -n geo-stack rollout status deployment/minio --timeout=300s
kubectl -n geo-stack wait --for=condition=complete job/minio-init --timeout=300s

bash scripts/api-load.sh
kubectl -n geo-stack delete pod -l app=api --ignore-not-found
kubectl -n geo-stack rollout status deployment/api --timeout=180s

bash scripts/status.sh
