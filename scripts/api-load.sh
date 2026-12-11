#!/usr/bin/env bash
# Build the API image on the host and import it into the k3d node.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

docker build -t geo-stack-api:dev .
k3d image import geo-stack-api:dev -c geo-stack
