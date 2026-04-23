CREATE TABLE bot_credentials (
    id UUID PRIMARY KEY,
    username_enc BYTEA NOT NULL,
    password_enc BYTEA NOT NULL,
    ws_token_enc BYTEA NOT NULL,
    dek_wrapped BYTEA NOT NULL,
    nonce BYTEA NOT NULL,
    key_version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE bots (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    mode TEXT NOT NULL CHECK (mode IN ('trade_dry','trade_live','backtest_worker')),
    base_url TEXT NOT NULL,
    ws_base_url TEXT NOT NULL,
    credential_id UUID NOT NULL REFERENCES bot_credentials(id),
    running_launch_ref TEXT,
    state TEXT NOT NULL DEFAULT 'offline' CHECK (state IN ('online','degraded','offline','auth_expired')),
    api_version TEXT,
    version TEXT,
    force_entry_on BOOLEAN NOT NULL DEFAULT false,
    freqai_enabled BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_bots_state ON bots(state);
CREATE INDEX idx_bots_mode ON bots(mode);
