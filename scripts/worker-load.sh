#!/usr/bin/env bash
# Build the worker image on the host and import it into the k3d node.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

docker build -f Dockerfile.worker -t geo-stack-worker:dev .
k3d image import geo-stack-worker:dev -c geo-stack
