CREATE TABLE worker_tasks (
    id UUID PRIMARY KEY,
    task_type TEXT NOT NULL CHECK (task_type IN ('data_sync','backtest','validation')),
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','claimed','preparing','running','exporting','analyzing','uploading','completed','failed','canceled')),
    lease_id UUID,
    lease_owner TEXT,
    lease_expires_at TIMESTAMPTZ,
    attempt INTEGER NOT NULL DEFAULT 0,
    output_prefix TEXT,
    last_error_code TEXT,
    last_error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_worker_tasks_status_type ON worker_tasks(status, task_type);
CREATE INDEX idx_worker_tasks_lease_expires ON worker_tasks(lease_expires_at) WHERE lease_id IS NOT NULL;
