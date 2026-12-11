#!/usr/bin/env bash
# Upload the sample GeoJSON through the API and wait until the worker publishes it.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
sample="${1:-$root/examples/blocks.geojson}"
export API_URL="${API_URL:-http://127.0.0.1:8090}"
export PROVE_SAMPLE="$sample"

python3 - <<'PY'
import json, os, sys, time, urllib.error, urllib.request

api = os.environ["API_URL"].rstrip("/")
sample = os.environ["PROVE_SAMPLE"]
filename = os.path.basename(sample)

def call(url, data=None, method=None, timeout=30):
    req = urllib.request.Request(url, data=data, method=method)
    if data is not None and method == "POST":
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=timeout) as res:
            body = res.read()
            return res.status, body
    except urllib.error.HTTPError as err:
        detail = err.read().decode().strip()
        sys.exit(f"{url} returned {err.code}: {detail}")
    except urllib.error.URLError as err:
        target = url.split("?", 1)[0]
        sys.exit(f"could not reach {target}. Run `task up` and wait until `task status` shows the API ready. ({err.reason})")

status, body = call(
    f"{api}/api/uploads",
    data=json.dumps({"filename": filename}).encode(),
    method="POST",
)
created = json.loads(body)
with open(sample, "rb") as handle:
    payload = handle.read()
put_status, _ = call(created["upload_url"], data=payload, method="PUT", timeout=120)
if put_status not in (200, 204):
    sys.exit(f"upload failed ({put_status})")

job_id = created["job_id"]
print(f"queued {filename} as {job_id}", flush=True)
deadline = time.time() + 180
last = ""
while time.time() < deadline:
    _, raw = call(f"{api}/api/jobs", timeout=10)
    jobs = json.loads(raw)
    job = next((item for item in jobs if item["id"] == job_id), None)
    if job is None:
        sys.exit(f"job {job_id} disappeared from the catalog")
    state = job["status"]
    if state != last:
        print(state, flush=True)
        last = state
    if state == "published":
        print(f"published. Open http://127.0.0.1:5173 and choose {os.path.splitext(filename)[0]}")
        sys.exit(0)
    if state == "failed":
        sys.exit(job.get("error") or "conversion failed")
    time.sleep(2)

sys.exit("timed out waiting for the worker")
PY
