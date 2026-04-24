import { apiRequest, apiWrite } from "./client";
import type {
  BacktestDetail,
  BacktestRow,
  Bot,
  DataSnapshot,
  DeploymentDetail,
  DeploymentRow,
  FreqAISummary,
  LaunchManifest,
  Lock,
  PairlistSnapshot,
  ProfitSummary,
  Publishability,
  QualityGate,
  TradeStatus,
} from "./types";

type JsonRecord = Record<string, unknown>;
type DeploymentMode = "dry_run" | "live";

function jsonInit(method: string, body?: JsonRecord): RequestInit {
  return {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  };
}

export const hubApi = {
  listBots: () => apiRequest<Bot[]>("/bots"),
  getBot: (botId: string) => apiRequest<Bot>(`/bots/${botId}`),
  createBot: (payload: JsonRecord) => apiWrite<Bot>("/bots", jsonInit("POST", payload)),
  updateBot: (botId: string, payload: JsonRecord) =>
    apiWrite<Bot>(`/bots/${botId}`, jsonInit("PATCH", payload)),
  deleteBot: (botId: string) =>
    apiWrite<void>(`/bots/${botId}`, { method: "DELETE" }),
  botAction: (botId: string, action: string, payload?: JsonRecord) =>
    apiWrite<void>(
      `/bots/${botId}/actions/${action}`,
      jsonInit("POST", payload),
    ),

  getBotStatus: (botId: string) => apiRequest<TradeStatus[]>(`/bots/${botId}/status`),
  getBotProfit: (botId: string) => apiRequest<ProfitSummary>(`/bots/${botId}/profit`),
  getBotLocks: (botId: string) =>
    apiRequest<{ locks: Lock[] }>(`/bots/${botId}/locks`),

  getRuntimeConfig: (botId: string) =>
    apiRequest<JsonRecord>(`/bots/${botId}/config`),
  updateRuntimeConfig: (botId: string, payload: JsonRecord) =>
    apiWrite<{ diff: Array<{ path: string; before: string; after: string }> }>(
      `/bots/${botId}/config/runtime`,
      jsonInit("PUT", payload),
    ),
  reloadRuntimeConfig: (botId: string) =>
    apiWrite<void>(`/bots/${botId}/config/reload`, jsonInit("POST")),

  listDataSnapshots: () => apiRequest<DataSnapshot[]>("/data-snapshots"),
  getDataSnapshot: (snapshotId: string) =>
    apiRequest<DataSnapshot>(`/data-snapshots/${snapshotId}`),
  createDataSnapshot: (payload: JsonRecord) =>
    apiWrite<DataSnapshot>("/data-snapshots", jsonInit("POST", payload)),

  resolvePairlist: (payload: JsonRecord) =>
    apiWrite<PairlistSnapshot>("/pairlists/resolve", jsonInit("POST", payload)),
  getPairlist: (snapshotId: string) =>
    apiRequest<PairlistSnapshot>(`/pairlists/${snapshotId}`),
  getLaunchManifest: (manifestId: string) =>
    apiRequest<LaunchManifest>(`/launch-manifests/${manifestId}`),

  listBacktests: () => apiRequest<BacktestRow[]>("/backtests"),
  getBacktest: (taskId: string) => apiRequest<BacktestDetail>(`/backtests/${taskId}`),
  createBacktest: (payload: JsonRecord) =>
    apiWrite<{ task_id: string; status: string }>(
      "/backtests",
      jsonInit("POST", payload),
    ),

  getValidations: (taskId: string) =>
    apiRequest<{ publishability: Publishability; gates: QualityGate[] }>(
      `/backtests/${taskId}/validations`,
    ),
  enqueueValidation: (taskId: string, gateType: string, payload?: JsonRecord) =>
    apiWrite<{ task_id: string; gate_id: string; status: string }>(
      `/backtests/${taskId}/validations/${gateType}`,
      jsonInit("POST", payload),
    ),
  overrideGate: (taskId: string, gateId: string, reason: string) =>
    apiWrite<{ status: string }>(
      `/backtests/${taskId}/validations/${gateId}/override`,
      jsonInit("POST", { reason }),
    ),
  publishDryRun: (taskId: string, targetBotId: string) =>
    apiWrite<{ deployment_id: string }>(
      `/backtests/${taskId}/publish/dry-run`,
      jsonInit("POST", { target_bot_id: targetBotId }),
    ),
  publishLive: (taskId: string, targetBotId: string, confirmPhrase: string) =>
    apiWrite<{ deployment_id: string }>(
      `/backtests/${taskId}/publish/live`,
      jsonInit("POST", { target_bot_id: targetBotId, confirm_phrase: confirmPhrase }),
    ),

  listDeployments: (mode: DeploymentMode) =>
    apiRequest<DeploymentRow[]>(`/deployments?mode=${mode}`),
  getDeployment: (deploymentId: string) =>
    apiRequest<DeploymentDetail>(`/deployments/${deploymentId}`),

  getFreqAISummary: (botId: string) =>
    apiRequest<FreqAISummary>(`/bots/${botId}/freqai/summary`),
  getFreqAIPredictions: (botId: string) =>
    apiRequest<JsonRecord>(`/bots/${botId}/freqai/predictions`),
  getFreqAITraining: (botId: string) =>
    apiRequest<JsonRecord>(`/bots/${botId}/freqai/training`),
  getFreqAIFeatures: (botId: string) =>
    apiRequest<{ feature_columns: string[] }>(`/bots/${botId}/freqai/features`),
};
