CREATE TABLE deployments (
    id UUID PRIMARY KEY,
    source_task_id UUID REFERENCES worker_tasks(id),
    target_bot_id UUID NOT NULL REFERENCES bots(id),
    launch_manifest_id UUID NOT NULL REFERENCES launch_manifests(id),
    mode TEXT NOT NULL CHECK (mode IN ('dry_run','live')),
    drift_status TEXT CHECK (drift_status IN ('no_drift','drift','error')),
    observed_at TIMESTAMPTZ,
    created_by UUID NOT NULL REFERENCES hub_users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_deployments_bot_mode ON deployments(target_bot_id, mode, created_at DESC);
CREATE INDEX idx_deployments_source_task ON deployments(source_task_id);
