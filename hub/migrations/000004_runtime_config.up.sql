CREATE TABLE config_snapshots (
    id UUID PRIMARY KEY,
    sha256 BYTEA NOT NULL UNIQUE,
    s3_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE launch_manifests (
    id UUID PRIMARY KEY,
    strategy_revision_id UUID,
    config_ref TEXT NOT NULL,
    data_snapshot_id UUID,
    pairlist_snapshot_id UUID,
    config_files JSONB NOT NULL DEFAULT '[]'::jsonb,
    cli_args JSONB NOT NULL DEFAULT '[]'::jsonb,
    env_overrides_ref TEXT,
    image_digest TEXT,
    target_freqtrade_version TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_launch_manifests_config_ref ON launch_manifests(config_ref);

CREATE TABLE bot_runtime_snapshots (
    id UUID PRIMARY KEY,
    bot_id UUID NOT NULL REFERENCES bots(id),
    launch_manifest_id UUID NOT NULL REFERENCES launch_manifests(id),
    observed_config_ref TEXT NOT NULL,
    drift_status TEXT NOT NULL CHECK (drift_status IN ('no_drift','drift','error')),
    drift_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    observed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_bot_runtime_snapshots_bot ON bot_runtime_snapshots(bot_id, observed_at DESC);
