import { useQuery } from "@tanstack/react-query";
import { useNavigate, useParams } from "react-router-dom";

import { apiRequest } from "../../lib/api/client";
import { useAuth } from "../auth/authStore";

type ValidationResponse = {
  publishability: {
    status: string;
    reason: string;
  };
  gates: Array<{
    gate_type: string;
    status: string;
    coverage_pct?: number;
  }>;
};

type BotSummary = {
  id: string;
  name: string;
  mode: string;
};

export function BacktestDetailPage() {
  const { taskId = "" } = useParams();
  const navigate = useNavigate();
  const user = useAuth((state) => state.user);

  const query = useQuery({
    queryKey: ["backtest", taskId, "validations"],
    queryFn: () => apiRequest<ValidationResponse>(`/backtests/${taskId}/validations`),
  });
  const botsQuery = useQuery({
    queryKey: ["bots", "dry-run-targets"],
    queryFn: () => apiRequest<BotSummary[]>("/bots"),
  });

  const publishability = query.data?.publishability;
  const gates = query.data?.gates ?? [];
  const dryRunBots = (botsQuery.data ?? []).filter((bot) => bot.mode === "trade_dry");
  const targetBotID = dryRunBots[0]?.id;
  const isPublishable = publishability?.status === "publishable" && Boolean(targetBotID);

  async function handlePublishDryRun() {
    if (!targetBotID) {
      return;
    }
    if (!globalThis.confirm("确认发布到 dry-run Bot 吗？")) {
      return;
    }

    const response = await apiRequest<{ deployment_id: string }>(
      `/backtests/${taskId}/publish/dry-run`,
      {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Idempotency-Key":
            globalThis.crypto?.randomUUID?.() ?? `publish-dry-run-${taskId}`,
        },
        body: JSON.stringify({ target_bot_id: targetBotID }),
      },
    );

    navigate(`/deployments/${response.deployment_id}`);
  }

  return (
    <section className="space-y-6">
      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
        <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">Publishability</div>
        <div className="mt-3 text-2xl font-semibold text-zinc-100" data-testid="publishability-status">
          {publishability?.status ?? "loading"}
        </div>
        <div className="mt-2 text-sm text-zinc-400" data-testid="publishability-reason">
          {publishability?.reason ?? ""}
        </div>
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        {gates.map((gate) => (
          <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5" key={gate.gate_type}>
            <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">{gate.gate_type}</div>
            <div className="mt-3 text-xl font-semibold text-zinc-100" data-testid={`gate-${gate.gate_type}-status`}>
              {gate.status}
            </div>
            {user?.role === "admin" ? (
              <button
                className="mt-4 rounded-lg border border-zinc-700 px-3 py-2 text-sm text-zinc-100"
                data-testid={`gate-override-${gate.gate_type}`}
                type="button"
              >
                Override
              </button>
            ) : null}
          </div>
        ))}
      </div>

      <button
        className="rounded-lg bg-zinc-100 px-4 py-2 text-sm font-medium text-zinc-950 disabled:cursor-not-allowed disabled:opacity-60"
        data-testid="publish-dry-run"
        disabled={!isPublishable}
        onClick={() => void handlePublishDryRun()}
        type="button"
      >
        Publish Dry-Run
      </button>
    </section>
  );
}
