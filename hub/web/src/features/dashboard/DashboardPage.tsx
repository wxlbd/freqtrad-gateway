import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";

import { apiRequest } from "../../lib/api/client";

type AggregateOpenTrades = {
  total: number;
};

type AggregateProfit = {
  profit_pct?: number;
  total_profit_pct?: number;
};

type BotSummary = {
  id: string;
  name: string;
  mode: string;
  state: string;
  version?: string;
};

export function DashboardPage() {
  const navigate = useNavigate();
  const openTradesQuery = useQuery({
    queryKey: ["aggregate", "open-trades"],
    queryFn: () => apiRequest<AggregateOpenTrades>("/aggregate/open-trades"),
    refetchInterval: 30_000,
  });

  const profitQuery = useQuery({
    queryKey: ["aggregate", "profit"],
    queryFn: () => apiRequest<AggregateProfit>("/aggregate/profit"),
    refetchInterval: 30_000,
  });

  const botsQuery = useQuery({
    queryKey: ["bots"],
    queryFn: () => apiRequest<BotSummary[]>("/bots"),
    refetchInterval: 30_000,
  });

  const profitPct =
    profitQuery.data?.profit_pct ?? profitQuery.data?.total_profit_pct ?? 0;

  return (
    <section className="space-y-6">
      <div className="grid gap-4 md:grid-cols-2">
        <article className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
          <p className="text-xs uppercase tracking-[0.24em] text-zinc-500">
            总开放交易
          </p>
          <p className="mt-3 text-3xl font-semibold" data-testid="aggregate-open-trades">
            {openTradesQuery.data?.total ?? 0}
          </p>
        </article>
        <article className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
          <p className="text-xs uppercase tracking-[0.24em] text-zinc-500">
            总收益
          </p>
          <p className="mt-3 text-3xl font-semibold" data-testid="aggregate-profit-pct">
            {profitPct}%
          </p>
        </article>
      </div>

      <div className="overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-900/70">
        <table className="min-w-full border-collapse text-sm">
          <thead className="bg-zinc-900 text-zinc-400">
            <tr>
              <th className="px-4 py-3 text-left font-medium">ID</th>
              <th className="px-4 py-3 text-left font-medium">名称</th>
              <th className="px-4 py-3 text-left font-medium">模式</th>
              <th className="px-4 py-3 text-left font-medium">状态</th>
              <th className="px-4 py-3 text-left font-medium">版本</th>
            </tr>
          </thead>
          <tbody>
            {(botsQuery.data ?? []).map((bot) => (
              <tr
                className="cursor-pointer border-t border-zinc-800 text-zinc-200 transition hover:bg-zinc-800/40"
                data-testid={`bot-row-${bot.id}`}
                key={bot.id}
                onClick={() => navigate(`/bots/${bot.id}/overview`)}
              >
                <td className="px-4 py-3">{bot.id}</td>
                <td className="px-4 py-3">{bot.name}</td>
                <td className="px-4 py-3">{bot.mode}</td>
                <td className="px-4 py-3">
                  <span className="rounded-full border border-zinc-700 px-2 py-1 text-xs uppercase tracking-wide">
                    {bot.state}
                  </span>
                </td>
                <td className="px-4 py-3">{bot.version ?? "-"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
