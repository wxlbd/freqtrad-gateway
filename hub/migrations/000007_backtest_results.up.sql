CREATE TABLE backtest_results (
    id UUID PRIMARY KEY,
    task_id UUID NOT NULL UNIQUE REFERENCES worker_tasks(id),
    report_zip_ref TEXT NOT NULL,
    report_meta_ref TEXT NOT NULL,
    signals_ref TEXT,
    analysis_prefix TEXT NOT NULL,
    metrics JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE quality_gates (
    id UUID PRIMARY KEY,
    backtest_task_id UUID NOT NULL REFERENCES worker_tasks(id),
    gate_type TEXT NOT NULL CHECK (gate_type IN ('lookahead','recursive')),
    status TEXT NOT NULL CHECK (status IN ('pending','passed','failed','unverified')),
    coverage_pct NUMERIC(5,2),
    summary_ref TEXT,
    override_by UUID,
    override_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_quality_gates_task_type ON quality_gates(backtest_task_id, gate_type);
