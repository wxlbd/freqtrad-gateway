export type ErrorEnvelope = {
  error: {
    code: string;
    message: string;
    request_id?: string;
    details?: unknown;
  };
};

export type SuccessEnvelope<T> = {
  data: T;
  meta?: Record<string, unknown>;
};

export type Role = "admin" | "operator" | "viewer";

export type User = {
  id: string;
  username: string;
  role: Role;
};

export type Bot = {
  id: string;
  name: string;
  mode: string;
  state: string;
  version?: string;
  api_version?: string;
  force_entry_on?: boolean;
  freqai_enabled?: boolean;
};

export type TradeStatus = {
  trade_id: number;
  pair: string;
  amount?: number;
  open_rate?: number;
  profit_pct?: number;
  [key: string]: unknown;
};

export type Lock = {
  id?: string;
  pair: string;
  reason: string;
  [key: string]: unknown;
};

export type ProfitSummary = {
  profit_all_percent?: number;
  profit_all_coin?: number;
  profit_pct?: number;
  total_profit_pct?: number;
  trade_count?: number;
  [key: string]: unknown;
};

export type BacktestRow = {
  task_id: string;
  strategy: string;
  status: string;
  publishable: boolean;
  task_type?: string;
  created_at?: string;
  updated_at?: string;
};

export type BacktestDetail = {
  task_id: string;
  task_type: string;
  status: string;
  launch_manifest_id?: string;
  data_snapshot_id?: string;
  strategy_ref?: string;
  events: Array<{
    event_seq: number;
    phase: string;
    progress_pct?: number;
    message?: string;
  }>;
  result: null | {
    metrics: Record<string, unknown>;
    artifact_prefix?: string;
  };
};

export type QualityGate = {
  id?: string;
  gate_type: string;
  status: string;
  coverage_pct?: number;
  override_by?: string;
  override_reason?: string;
};

export type Publishability = {
  status: "publishable" | "not_publishable" | string;
  reason: string;
};

export type DataSnapshot = {
  id: string;
  exchange: string;
  trading_mode: string;
  candle_types: string[];
  timeframes: string[];
  timerange: string;
  pairlist_snapshot_id: string;
  startup_buffer_candles: number;
  status: string;
  datadir_ref: string;
  created_at: string;
};

export type PairlistSnapshot = {
  id: string;
  source_type: string;
  pair_count: number;
  pairlist_ref?: string;
  created_at?: string;
};

export type LaunchManifest = {
  id: string;
  strategy_revision_id?: string;
  config_ref?: string;
  config_snapshot_id?: string;
  data_snapshot_id: string;
  pairlist_snapshot_id: string;
  image_digest?: string;
  target_freqtrade_version?: string;
  created_at?: string;
};

export type DeploymentRow = {
  deployment_id: string;
  mode?: "dry_run" | "live" | string;
  target_bot?: string;
  target_bot_id?: string;
  launch_manifest_id: string;
  drift_status: string;
  created_at: string;
  created_by: string;
};

export type DeploymentDetail = DeploymentRow & {
  config_ref: string;
  data_snapshot_id: string;
  pairlist_snapshot_id: string;
  image_digest: string;
  target_freqtrade_version: string;
};

export type FreqAISummary = {
  enabled: boolean;
  live_retrain_hours: number;
  identifier: string;
  target_columns: string[];
};
