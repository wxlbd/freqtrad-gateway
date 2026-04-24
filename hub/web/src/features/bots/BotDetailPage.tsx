import { type ComponentProps, useEffect, useState } from "react";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { NavLink, Outlet, useOutletContext, useParams } from "react-router-dom";

import { ApiError, apiRequest } from "../../lib/api/client";
import { sharedWSClient, type Envelope, type WSClient } from "../../lib/ws/client";

type BotSummary = {
  id: string;
  name: string;
  mode: string;
  state: string;
  version?: string;
  api_version?: string;
  force_entry_on?: boolean;
  freqai_enabled?: boolean;
};

type RuntimeConfig = Record<string, unknown> & {
  state?: string;
  strategy?: string;
  timeframe?: string;
  version?: string;
  api_version?: string;
  max_open_trades?: number;
  runmode?: string;
};

export type TradeStatus = {
  trade_id: number;
  pair: string;
  amount?: number;
  open_rate?: number;
  profit_pct?: number;
};

export type Lock = {
  id?: string;
  pair: string;
  reason: string;
};

type ProfitSummary = {
  profit_all_percent?: number;
  profit_all_coin?: number;
  trade_count?: number;
};

export type WSClientLike = Pick<WSClient, "subscribe">;

type BotNavigationItem = {
  path: string;
  label: string;
};

export type BotWorkspaceContextValue = {
  botId: string;
  bot?: BotSummary;
  runtimeConfig?: RuntimeConfig;
  trades: TradeStatus[];
  locks: Lock[];
  profit?: ProfitSummary;
  events: Envelope[];
  authExpired: boolean;
};

const workspaceNav: BotNavigationItem[] = [
  { path: "overview", label: "概览" },
  { path: "trades", label: "交易" },
  { path: "charts", label: "图表" },
  { path: "config", label: "配置" },
  { path: "freqai", label: "FreqAI" },
];

const invalidatingEventTypes = new Set(["entry", "exit", "bot_state"]);

export function BotDetailPage({
  wsClient = sharedWSClient,
}: {
  wsClient?: WSClientLike;
}) {
  const { id = "" } = useParams();
  const queryClient = useQueryClient();
  const [events, setEvents] = useState<Envelope[]>([]);

  const botsQuery = useQuery({
    queryKey: ["bots"],
    queryFn: () => apiRequest<BotSummary[]>("/bots"),
    enabled: Boolean(id),
    retry: false,
    refetchInterval: 30_000,
  });

  const runtimeConfigQuery = useQuery({
    queryKey: ["bot", id, "config"],
    queryFn: () => apiRequest<RuntimeConfig>(`/bots/${id}/config`),
    enabled: Boolean(id),
    retry: false,
  });

  const statusQuery = useQuery({
    queryKey: ["bot", id, "status"],
    queryFn: () => apiRequest<TradeStatus[]>(`/bots/${id}/status`),
    enabled: Boolean(id),
    retry: false,
  });

  const profitQuery = useQuery({
    queryKey: ["bot", id, "profit"],
    queryFn: () => apiRequest<ProfitSummary>(`/bots/${id}/profit`),
    enabled: Boolean(id),
    retry: false,
  });

  const locksQuery = useQuery({
    queryKey: ["bot", id, "locks"],
    queryFn: () => apiRequest<{ locks: Lock[] }>(`/bots/${id}/locks`),
    enabled: Boolean(id),
    retry: false,
  });

  const bot = botsQuery.data?.find((item) => item.id === id);
  const authExpired =
    bot?.state === "auth_expired" ||
    isBotAuthExpired(runtimeConfigQuery.error) ||
    isBotAuthExpired(statusQuery.error) ||
    isBotAuthExpired(profitQuery.error) ||
    isBotAuthExpired(locksQuery.error);

  useEffect(() => {
    setEvents([]);
  }, [id]);

  useEffect(() => {
    if (!id) {
      return undefined;
    }

    return wsClient.subscribe([id], (event) => {
      if (event.bot_id !== id) {
        return;
      }

      setEvents((current) => [event, ...current].slice(0, 20));

      if (!invalidatingEventTypes.has(event.type)) {
        return;
      }

      void queryClient.invalidateQueries({ queryKey: ["bots"] });
      void queryClient.invalidateQueries({ queryKey: ["bot", id, "config"] });
      void queryClient.invalidateQueries({ queryKey: ["bot", id, "status"] });
      void queryClient.invalidateQueries({ queryKey: ["bot", id, "profit"] });
      void queryClient.invalidateQueries({ queryKey: ["bot", id, "locks"] });
    });
  }, [id, queryClient, wsClient]);

  const context: BotWorkspaceContextValue = {
    botId: id,
    bot,
    runtimeConfig: runtimeConfigQuery.data,
    trades: statusQuery.data ?? [],
    locks: locksQuery.data?.locks ?? [],
    profit: profitQuery.data,
    events,
    authExpired,
  };

  return (
    <section className="space-y-6">
      {authExpired ? (
        <div
          className="rounded-2xl border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-200"
          role="alert"
        >
          需要重新授权
        </div>
      ) : null}

      <header className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
        <div className="flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
            <div className="space-y-3">
            <div className="text-xs tracking-[0.28em] text-zinc-500">
              机器人工作区
            </div>
            <div className="space-y-2">
              <h1 className="text-3xl font-semibold tracking-tight text-zinc-50" data-testid="bot-workspace-title">
                {bot?.name ?? id}
              </h1>
              <p className="text-sm text-zinc-400">{id}</p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-3 text-sm text-zinc-200">
            <StateChip
              data-testid="bot-connectivity-state"
              label={bot?.state ?? "unknown"}
              tone={connectivityTone(bot?.state)}
            />
            <MetaChip label={`模式 ${bot?.mode ?? runtimeConfigQuery.data?.runmode ?? "-"}`} />
            <MetaChip label={`策略 ${stringValue(runtimeConfigQuery.data?.strategy) ?? "-"}`} />
            <MetaChip label={`周期 ${stringValue(runtimeConfigQuery.data?.timeframe) ?? "-"}`} />
            <MetaChip label={`版本 ${bot?.version ?? stringValue(runtimeConfigQuery.data?.version) ?? "-"}`} />
          </div>
        </div>
      </header>

      <nav className="flex flex-wrap gap-3">
        {workspaceNav.map((item) => (
          <NavLink
            className={({ isActive }) =>
              [
                "rounded-full border px-4 py-2 text-sm transition",
                isActive
                  ? "border-zinc-500 bg-zinc-100 text-zinc-950"
                  : "border-zinc-800 bg-zinc-900/70 text-zinc-300 hover:border-zinc-600 hover:text-zinc-100",
              ].join(" ")
            }
            key={item.path}
            to={item.path}
          >
            {item.label}
          </NavLink>
        ))}
      </nav>

      <Outlet context={context} />
    </section>
  );
}

export function useBotWorkspace() {
  return useOutletContext<BotWorkspaceContextValue>();
}

function isBotAuthExpired(error: unknown) {
  return error instanceof ApiError && error.code === "BOT_AUTH_EXPIRED";
}

function connectivityTone(state?: string) {
  switch (state) {
    case "online":
      return "success";
    case "degraded":
      return "warning";
    case "offline":
    case "auth_expired":
      return "danger";
    default:
      return "neutral";
  }
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}

function MetaChip({ label }: { label: string }) {
  return (
    <span className="rounded-full border border-zinc-800 bg-zinc-950/70 px-3 py-1.5 text-sm text-zinc-300">
      {label}
    </span>
  );
}

function StateChip({
  label,
  tone,
  ...props
}: ComponentProps<"span"> & {
  label: string;
  tone: "success" | "warning" | "danger" | "neutral";
}) {
  const toneClass =
    tone === "success"
      ? "border-emerald-400/30 bg-emerald-500/10 text-emerald-200"
      : tone === "warning"
        ? "border-amber-400/30 bg-amber-500/10 text-amber-200"
        : tone === "danger"
          ? "border-rose-400/30 bg-rose-500/10 text-rose-200"
          : "border-zinc-700 bg-zinc-950/70 text-zinc-300";

  return (
    <span
      {...props}
      className={`rounded-full border px-3 py-1.5 text-sm font-medium uppercase tracking-wide ${toneClass}`}
    >
      {label}
    </span>
  );
}
