import { useQuery } from "@tanstack/react-query";

import { apiRequest } from "../../lib/api/client";
import type { WSClientLike } from "./BotDetailPage";
import { useBotWorkspace } from "./BotDetailPage";

type CandleResponse = {
  pair: string;
  timeframe: string;
  candles: Array<[number, number, number, number, number, number]>;
};

export function BotChartsPage({ wsClient: _wsClient }: { wsClient?: WSClientLike } = {}) {
  const { botId, events, runtimeConfig, trades } = useBotWorkspace();
  const pair = trades[0]?.pair ?? "";
  const timeframe = stringValue(runtimeConfig?.timeframe) ?? "";
  const candlesQuery = useQuery({
    queryKey: ["bot", botId, "candles", pair, timeframe],
    queryFn: () =>
      apiRequest<CandleResponse>(
        `/bots/${botId}/candles?pair=${encodeURIComponent(pair)}&timeframe=${encodeURIComponent(timeframe)}&limit=48`,
      ),
    enabled: Boolean(botId && pair && timeframe),
    retry: false,
  });

  const candles = candlesQuery.data?.candles ?? [];
  const closes = candles.map((item) => Number(item[4])).filter((value) => Number.isFinite(value));
  const low = closes.length === 0 ? 0 : Math.min(...closes);
  const high = closes.length === 0 ? 0 : Math.max(...closes);
  const span = Math.max(high - low, 1);

  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,1.5fr),minmax(340px,1fr)]">
      <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div className="space-y-1">
            <h2 className="text-lg font-semibold text-zinc-100">运行时 K 线</h2>
            <p className="text-sm text-zinc-400">默认读取当前开放交易的交易对与运行周期。</p>
          </div>
          <div className="flex flex-wrap gap-2 text-sm text-zinc-300">
            <span className="rounded-full border border-zinc-800 bg-zinc-950/70 px-3 py-1.5">
              交易对 {pair || "-"}
            </span>
            <span className="rounded-full border border-zinc-800 bg-zinc-950/70 px-3 py-1.5">
              周期 {timeframe || "-"}
            </span>
          </div>
        </div>

        {!pair || !timeframe ? (
          <div className="rounded-2xl border border-dashed border-zinc-800 bg-zinc-950/50 px-4 py-5 text-sm text-zinc-400">
            当前无法推导图表参数。需要存在开放交易且运行配置中包含 timeframe。
          </div>
        ) : (
          <div className="space-y-4">
            <div
              className="flex h-64 items-end gap-2 rounded-2xl border border-zinc-800 bg-gradient-to-b from-zinc-950 to-zinc-900 px-4 py-5"
              data-testid="bot-candles-chart"
            >
              {candles.length === 0 ? (
                <div className="text-sm text-zinc-500">暂无 K 线数据。</div>
              ) : (
                candles.map((candle, index) => {
                  const close = Number(candle[4]);
                  const height = `${24 + ((close - low) / span) * 176}px`;
                  const active = index === candles.length - 1;

                  return (
                    <div className="flex flex-1 flex-col items-center gap-2" key={`${candle[0]}-${index}`}>
                      <div
                        className={
                          active
                            ? "w-full rounded-t-2xl bg-gradient-to-t from-emerald-500 to-cyan-300"
                            : "w-full rounded-t-2xl bg-gradient-to-t from-zinc-600 to-zinc-300"
                        }
                        style={{ height }}
                      />
                    </div>
                  );
                })
              )}
            </div>

            <div className="grid gap-4 md:grid-cols-3">
              <MetricTile
                label="最近收盘"
                value={formatNumber(closes.length === 0 ? undefined : closes[closes.length - 1])}
              />
              <MetricTile label="区间最低" value={formatNumber(low)} />
              <MetricTile label="区间最高" value={formatNumber(high)} />
            </div>
          </div>
        )}
      </section>

      <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
        <div className="mb-4 space-y-1">
          <h2 className="text-lg font-semibold text-zinc-100">实时事件</h2>
          <p className="text-sm text-zinc-400">展示 Gateway 转发过来的最近事件。</p>
        </div>

        <div className="space-y-3">
          {events.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-zinc-800 bg-zinc-950/50 px-4 py-5 text-sm text-zinc-400">
              当前没有新的事件流入。
            </div>
          ) : (
            events.map((event) => (
              <div
                className="rounded-2xl border border-zinc-800 bg-zinc-950/60 px-4 py-3"
                data-testid={`bot-event-row-${event.event_id}`}
                key={event.event_id}
              >
                <div className="flex items-center justify-between gap-3">
                  <span className="text-sm font-medium uppercase tracking-wide text-zinc-100">{event.type}</span>
                  <span className="text-xs text-zinc-500">{event.ts}</span>
                </div>
                <div className="mt-2 text-sm text-zinc-300">{describeEvent(event.data)}</div>
              </div>
            ))
          )}
        </div>
      </section>
    </div>
  );
}

function MetricTile({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-2xl border border-zinc-800 bg-zinc-950/60 px-4 py-4">
      <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">{label}</div>
      <div className="mt-3 text-xl font-semibold text-zinc-100">{value}</div>
    </div>
  );
}

function describeEvent(data: unknown) {
  if (!data || typeof data !== "object") {
    return "无附加数据";
  }

  const record = data as Record<string, unknown>;
  const pair = typeof record.pair === "string" ? record.pair : undefined;
  const side = typeof record.side === "string" ? record.side : undefined;

  if (pair && side) {
    return `${pair} · ${side}`;
  }

  if (pair) {
    return pair;
  }

  return JSON.stringify(data);
}

function formatNumber(value?: number) {
  return typeof value === "number" && Number.isFinite(value) ? value.toFixed(2) : "-";
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
