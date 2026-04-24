import type { ReactNode } from "react";

import type { WSClientLike } from "./BotDetailPage";
import { useBotWorkspace } from "./BotDetailPage";

export function BotOverviewPage({ wsClient: _wsClient }: { wsClient?: WSClientLike } = {}) {
  const { authExpired, bot, locks, profit, runtimeConfig, trades } = useBotWorkspace();
  const runtimeState = authExpired ? "expired" : stringValue(runtimeConfig?.state ?? runtimeConfig?.runmode) ?? "unknown";
  const strategy = stringValue(runtimeConfig?.strategy) ?? "-";
  const timeframe = stringValue(runtimeConfig?.timeframe) ?? "-";
  const maxOpenTrades =
    typeof runtimeConfig?.max_open_trades === "number" ? String(runtimeConfig.max_open_trades) : "-";

  return (
    <div className="space-y-6">
      <div className="grid gap-4 md:grid-cols-2 2xl:grid-cols-4">
        <MetricCard label="运行态">
          <span data-testid="bot-runtime-state">{runtimeState}</span>
        </MetricCard>
        <MetricCard label="开放交易" subtext={`上限 ${maxOpenTrades}`}>
          <span data-testid="bot-open-trades">{trades.length}</span>
        </MetricCard>
        <MetricCard label="收益">
          <span data-testid="bot-profit-pct">{formatPercent(profit?.profit_all_percent)}</span>
        </MetricCard>
        <MetricCard label="策略基线" subtext={`模式 ${bot?.mode ?? "-"}`}>
          <div className="space-y-1 text-base font-medium text-zinc-100">
            <div>{strategy}</div>
            <div className="text-sm font-normal text-zinc-400">{timeframe}</div>
          </div>
        </MetricCard>
      </div>

      <div className="grid gap-6 xl:grid-cols-[minmax(0,2fr),minmax(320px,1fr)]">
        <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
          <SectionHeader
            description="当前打开仓位与基础盈亏"
            title="开放交易"
          />

          {trades.length === 0 ? (
            <EmptyState message="当前没有开放交易。" />
          ) : (
            <div className="overflow-hidden rounded-2xl border border-zinc-800">
              <table className="min-w-full border-collapse text-sm" data-testid="bot-open-trades-table">
                <thead className="bg-zinc-950/80 text-zinc-400">
                  <tr>
                    <th className="px-4 py-3 text-left font-medium">交易 ID</th>
                    <th className="px-4 py-3 text-left font-medium">交易对</th>
                    <th className="px-4 py-3 text-left font-medium">仓位</th>
                    <th className="px-4 py-3 text-left font-medium">开仓价</th>
                    <th className="px-4 py-3 text-left font-medium">浮盈%</th>
                  </tr>
                </thead>
                <tbody>
                  {trades.map((trade) => (
                    <tr
                      className="border-t border-zinc-800 text-zinc-200"
                      data-testid={`bot-trade-row-${trade.trade_id}`}
                      key={trade.trade_id}
                    >
                      <td className="px-4 py-3">{trade.trade_id}</td>
                      <td className="px-4 py-3">{trade.pair}</td>
                      <td className="px-4 py-3">{formatDecimal(trade.amount)}</td>
                      <td className="px-4 py-3">{formatDecimal(trade.open_rate)}</td>
                      <td className="px-4 py-3">{formatPercent(trade.profit_pct)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>

        <div className="space-y-6">
          <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
            <SectionHeader description="频率、模式与运行配置快照" title="运行概览" />
            <dl className="space-y-4 text-sm">
              <MetaRow label="模式" value={bot?.mode ?? "-"} />
              <MetaRow label="策略" value={strategy} />
              <MetaRow label="周期" value={timeframe} />
              <MetaRow label="最大开仓" value={maxOpenTrades} />
            </dl>
          </section>

          <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
            <SectionHeader description="当前锁仓与冷却限制" title="锁状态" />
            <div className="space-y-3">
              {locks.length === 0 ? (
                <EmptyState message="当前没有锁记录。" />
              ) : (
                locks.map((lock, index) => (
                  <div
                    className="rounded-2xl border border-zinc-800 bg-zinc-950/60 px-4 py-3 text-sm text-zinc-200"
                    data-testid={`bot-lock-row-${lock.id ?? index}`}
                    key={lock.id ?? `${lock.pair}-${lock.reason}-${index}`}
                  >
                    <div className="font-medium text-zinc-100">{lock.pair}</div>
                    <div className="mt-1 text-zinc-400">{lock.reason}</div>
                  </div>
                ))
              )}
            </div>
          </section>
        </div>
      </div>
    </div>
  );
}

function MetricCard({
  children,
  label,
  subtext,
}: {
  children: ReactNode;
  label: string;
  subtext?: string;
}) {
  return (
    <article className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
      <p className="text-xs uppercase tracking-[0.24em] text-zinc-500">{label}</p>
      <div className="mt-4 text-3xl font-semibold text-zinc-100">{children}</div>
      {subtext ? <p className="mt-3 text-sm text-zinc-400">{subtext}</p> : null}
    </article>
  );
}

function SectionHeader({ description, title }: { description: string; title: string }) {
  return (
    <div className="mb-4 space-y-1">
      <h2 className="text-lg font-semibold text-zinc-100">{title}</h2>
      <p className="text-sm text-zinc-400">{description}</p>
    </div>
  );
}

function MetaRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-4 border-b border-zinc-800/80 pb-3 last:border-b-0 last:pb-0">
      <dt className="text-zinc-500">{label}</dt>
      <dd className="text-right font-medium text-zinc-100">{value}</dd>
    </div>
  );
}

function EmptyState({ message }: { message: string }) {
  return (
    <div className="rounded-2xl border border-dashed border-zinc-800 bg-zinc-950/50 px-4 py-5 text-sm text-zinc-400">
      {message}
    </div>
  );
}

function formatDecimal(value?: number) {
  return typeof value === "number" ? value.toFixed(4) : "-";
}

function formatPercent(value?: number) {
  return typeof value === "number" ? `${value}%` : "-";
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
