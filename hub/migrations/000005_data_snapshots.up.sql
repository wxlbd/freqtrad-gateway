CREATE TABLE pairlist_snapshots (
    id UUID PRIMARY KEY,
    source_type TEXT NOT NULL CHECK (source_type IN ('static','dynamic_resolved')),
    sha256 BYTEA NOT NULL UNIQUE,
    pairlist_ref TEXT NOT NULL,
    pair_count INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE data_snapshots (
    id UUID PRIMARY KEY,
    exchange TEXT NOT NULL,
    trading_mode TEXT NOT NULL CHECK (trading_mode IN ('spot','futures')),
    candle_types JSONB NOT NULL,
    timeframes JSONB NOT NULL,
    pairlist_snapshot_id UUID NOT NULL REFERENCES pairlist_snapshots(id),
    timerange TEXT NOT NULL,
    datadir_ref TEXT NOT NULL,
    startup_buffer_candles INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','preparing','ready','failed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_data_snapshots_status ON data_snapshots(status);
