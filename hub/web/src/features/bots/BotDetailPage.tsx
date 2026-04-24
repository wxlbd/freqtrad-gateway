import { useEffect, useState } from "react";

import { useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { Alert, Card, Descriptions, Space, Tabs, Tag, Typography } from "antd";
import { Outlet, useLocation, useNavigate, useOutletContext, useParams } from "react-router-dom";

import { ApiError } from "../../lib/api/client";
import { hubApi } from "../../lib/api/resources";
import type { Bot, Lock, ProfitSummary, TradeStatus } from "../../lib/api/types";
import { sharedWSClient, type Envelope, type WSClient } from "../../lib/ws/client";

type RuntimeConfig = Record<string, unknown> & {
  state?: string;
  strategy?: string;
  timeframe?: string;
  version?: string;
  api_version?: string;
  max_open_trades?: number;
  runmode?: string;
};

export type WSClientLike = Pick<WSClient, "subscribe">;

type WorkspaceQueries = ReturnType<typeof useWorkspaceQueries>;

export type BotWorkspaceContextValue = {
  botId: string;
  bot?: Bot;
  runtimeConfig?: RuntimeConfig;
  trades: TradeStatus[];
  locks: Lock[];
  profit?: ProfitSummary;
  events: Envelope[];
  authExpired: boolean;
};

const workspaceTabs = [
  { key: "overview", label: "概览" },
  { key: "trades", label: "交易" },
  { key: "charts", label: "图表" },
  { key: "config", label: "配置" },
  { key: "freqai", label: "FreqAI" },
];

const invalidatingEventTypes = new Set(["entry", "exit", "bot_state"]);

export function BotDetailPage({
  wsClient = sharedWSClient,
}: {
  wsClient?: WSClientLike;
}) {
  const { id = "" } = useParams();
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const queries = useWorkspaceQueries(id);
  const events = useBotEvents(id, queryClient, wsClient);
  const context = buildWorkspaceContext(id, queries, events);

  return (
    <section className="bot-workspace">
      {context.authExpired ? <AuthExpiredAlert /> : null}
      <WorkspaceHeader context={context} />
      <Tabs
        activeKey={activeTabKey(location.pathname)}
        items={workspaceTabs}
        onChange={(key) => navigate(`/bots/${id}/${key}`)}
      />
      <Outlet context={context} />
    </section>
  );
}

export function useBotWorkspace() {
  return useOutletContext<BotWorkspaceContextValue>();
}

function useWorkspaceQueries(id: string) {
  const botsQuery = useQuery({
    queryKey: ["bots"],
    queryFn: hubApi.listBots,
    enabled: Boolean(id),
    retry: false,
    refetchInterval: 30_000,
  });
  const runtimeConfigQuery = useQuery({
    queryKey: ["bot", id, "config"],
    queryFn: () => hubApi.getRuntimeConfig(id),
    enabled: Boolean(id),
    retry: false,
  });
  const statusQuery = useQuery({
    queryKey: ["bot", id, "status"],
    queryFn: () => hubApi.getBotStatus(id),
    enabled: Boolean(id),
    retry: false,
  });
  const profitQuery = useQuery({
    queryKey: ["bot", id, "profit"],
    queryFn: () => hubApi.getBotProfit(id),
    enabled: Boolean(id),
    retry: false,
  });
  const locksQuery = useQuery({
    queryKey: ["bot", id, "locks"],
    queryFn: () => hubApi.getBotLocks(id),
    enabled: Boolean(id),
    retry: false,
  });

  return { botsQuery, locksQuery, profitQuery, runtimeConfigQuery, statusQuery };
}

function useBotEvents(id: string, queryClient: QueryClient, wsClient: WSClientLike) {
  const [events, setEvents] = useState<Envelope[]>([]);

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
      invalidateRuntimeQueries(queryClient, id, event.type);
    });
  }, [id, queryClient, wsClient]);

  return events;
}

function buildWorkspaceContext(
  id: string,
  queries: WorkspaceQueries,
  events: Envelope[],
): BotWorkspaceContextValue {
  const bot = queries.botsQuery.data?.find((item) => item.id === id);
  const authExpired =
    bot?.state === "auth_expired" ||
    isBotAuthExpired(queries.runtimeConfigQuery.error) ||
    isBotAuthExpired(queries.statusQuery.error) ||
    isBotAuthExpired(queries.profitQuery.error) ||
    isBotAuthExpired(queries.locksQuery.error);

  return {
    botId: id,
    bot,
    runtimeConfig: queries.runtimeConfigQuery.data as RuntimeConfig | undefined,
    trades: queries.statusQuery.data ?? [],
    locks: queries.locksQuery.data?.locks ?? [],
    profit: queries.profitQuery.data,
    events,
    authExpired,
  };
}

function WorkspaceHeader({ context }: { context: BotWorkspaceContextValue }) {
  const { bot, botId, runtimeConfig } = context;
  const state = bot?.state ?? "unknown";

  return (
    <Card className="bot-workspace-header">
      <Space className="bot-workspace-heading" orientation="vertical" size={4}>
        <Typography.Text type="secondary">机器人工作区</Typography.Text>
        <Typography.Title data-testid="bot-workspace-title" level={2}>
          {bot?.name ?? botId}
        </Typography.Title>
        <Typography.Text code>{botId}</Typography.Text>
      </Space>
      <Descriptions
        column={{ xs: 1, sm: 2, xl: 4 }}
        items={[
          { key: "state", label: "连接", children: <StateTag state={state} /> },
          { key: "mode", label: "模式", children: bot?.mode ?? runtimeConfig?.runmode ?? "-" },
          { key: "strategy", label: "策略", children: stringValue(runtimeConfig?.strategy) ?? "-" },
          { key: "timeframe", label: "周期", children: stringValue(runtimeConfig?.timeframe) ?? "-" },
          { key: "version", label: "版本", children: bot?.version ?? stringValue(runtimeConfig?.version) ?? "-" },
        ]}
      />
    </Card>
  );
}

function AuthExpiredAlert() {
  return (
    <Alert
      className="bot-auth-alert"
      role="alert"
      showIcon
      title="需要重新授权"
      type="warning"
    />
  );
}

function StateTag({ state }: { state: string }) {
  return (
    <Tag color={connectivityColor(state)} data-testid="bot-connectivity-state">
      {state}
    </Tag>
  );
}

function activeTabKey(pathname: string) {
  const key = pathname.split("/").filter(Boolean).at(-1);
  return workspaceTabs.some((item) => item.key === key) ? key : "overview";
}

function invalidateRuntimeQueries(queryClient: QueryClient, id: string, eventType: string) {
  if (!invalidatingEventTypes.has(eventType)) {
    return;
  }

  void queryClient.invalidateQueries({ queryKey: ["bots"] });
  void queryClient.invalidateQueries({ queryKey: ["bot", id, "config"] });
  void queryClient.invalidateQueries({ queryKey: ["bot", id, "status"] });
  void queryClient.invalidateQueries({ queryKey: ["bot", id, "profit"] });
  void queryClient.invalidateQueries({ queryKey: ["bot", id, "locks"] });
}

function isBotAuthExpired(error: unknown) {
  return error instanceof ApiError && error.code === "BOT_AUTH_EXPIRED";
}

function connectivityColor(state?: string) {
  if (state === "online") {
    return "green";
  }

  if (state === "degraded") {
    return "gold";
  }

  if (state === "offline" || state === "auth_expired") {
    return "red";
  }

  return "default";
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
