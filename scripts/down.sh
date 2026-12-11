#!/usr/bin/env bash
# Delete the k3d cluster. Bucket data lives on the cluster volume and goes with it.
set -euo pipefail

if k3d cluster list | awk 'NR > 1 { print $1 }' | grep -qx 'geo-stack'; then
  k3d cluster delete geo-stack
else
  echo "cluster geo-stack is not present"
fi
