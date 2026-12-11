CREATE TABLE IF NOT EXISTS jobs (
    id UUID PRIMARY KEY,
    filename TEXT NOT NULL,
    object_key TEXT NOT NULL,
    status TEXT NOT NULL,
    error TEXT,
    claim_token UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS layers (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    format TEXT NOT NULL,
    object_key TEXT NOT NULL,
    min_zoom INTEGER,
    max_zoom INTEGER,
    min_lon DOUBLE PRECISION,
    min_lat DOUBLE PRECISION,
    max_lon DOUBLE PRECISION,
    max_lat DOUBLE PRECISION,
    sidecar_key TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE jobs ADD COLUMN IF NOT EXISTS claim_token UUID;
ALTER TABLE layers ADD COLUMN IF NOT EXISTS sidecar_key TEXT;

CREATE INDEX IF NOT EXISTS jobs_queued_created_idx ON jobs (created_at) WHERE status = 'queued';
