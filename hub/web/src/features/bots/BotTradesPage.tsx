import type { WSClientLike } from "./BotDetailPage";
import { useBotWorkspace } from "./BotDetailPage";

export function BotTradesPage({ wsClient: _wsClient }: { wsClient?: WSClientLike } = {}) {
  const { trades } = useBotWorkspace();

  return (
    <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
      <div className="mb-4 space-y-1">
        <h2 className="text-lg font-semibold text-zinc-100">开放交易明细</h2>
        <p className="text-sm text-zinc-400">这里展示当前运行中的仓位、成本与浮盈状态。</p>
      </div>

      {trades.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-zinc-800 bg-zinc-950/50 px-4 py-5 text-sm text-zinc-400">
          当前没有开放交易。
        </div>
      ) : (
        <div className="overflow-hidden rounded-2xl border border-zinc-800">
          <table className="min-w-full border-collapse text-sm" data-testid="bot-trades-table">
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
  );
}

function formatDecimal(value?: number) {
  return typeof value === "number" ? value.toFixed(4) : "-";
}

function formatPercent(value?: number) {
  return typeof value === "number" ? `${value}%` : "-";
}
