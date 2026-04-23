import { useEffect } from "react";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams } from "react-router-dom";

import { ApiError, apiRequest } from "../../lib/api/client";
import { sharedWSClient, type Envelope, type WSClient } from "../../lib/ws/client";

type Lock = {
  id: string;
  pair: string;
  reason: string;
};

type WSClientLike = Pick<WSClient, "subscribe">;

export function BotDetailPage({
  wsClient = sharedWSClient,
}: {
  wsClient?: WSClientLike;
}) {
  const params = useParams();
  const botId = params.id ?? "";
  const queryClient = useQueryClient();

  const statusQuery = useQuery({
    queryKey: ["bot", botId, "status"],
    queryFn: () => apiRequest<Array<{ trade_id: number; pair: string }>>(`/bots/${botId}/status`),
    retry: false,
  });

  const countQuery = useQuery({
    queryKey: ["bot", botId, "count"],
    queryFn: () => apiRequest<{ current: number; max: number; total_stake: number }>(`/bots/${botId}/count`),
  });

  const profitQuery = useQuery({
    queryKey: ["bot", botId, "profit"],
    queryFn: () => apiRequest<{ profit_all_percent: number }>(`/bots/${botId}/profit`),
  });

  const locksQuery = useQuery({
    queryKey: ["bot", botId, "locks"],
    queryFn: () => apiRequest<{ locks: Lock[] }>(`/bots/${botId}/locks`),
  });

  useEffect(() => {
    if (!botId) {
      return undefined;
    }

    return wsClient.subscribe([botId], (event: Envelope) => {
      if (["entry", "exit", "bot_state"].includes(event.type)) {
        void queryClient.invalidateQueries({ queryKey: ["bot", botId, "status"] });
        void queryClient.invalidateQueries({ queryKey: ["bot", botId, "profit"] });
      }
    });
  }, [botId, queryClient, wsClient]);

  const statusError = statusQuery.error;
  const authExpired = statusError instanceof ApiError && statusError.code === "BOT_AUTH_EXPIRED";

  return (
    <section className="space-y-6">
      {authExpired ? (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-200" role="alert">
          需要重新授权
        </div>
      ) : null}

      <div className="grid gap-4 md:grid-cols-3">
        <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
          <p className="text-xs uppercase tracking-[0.24em] text-zinc-500">状态</p>
          <p className="mt-3 text-2xl font-semibold" data-testid="bot-status">
            {authExpired ? "expired" : "running"}
          </p>
        </div>
        <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
          <p className="text-xs uppercase tracking-[0.24em] text-zinc-500">开放交易</p>
          <p className="mt-3 text-2xl font-semibold" data-testid="bot-open-trades">
            {statusQuery.data?.length ?? 0}
          </p>
        </div>
        <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
          <p className="text-xs uppercase tracking-[0.24em] text-zinc-500">收益</p>
          <p className="mt-3 text-2xl font-semibold" data-testid="bot-profit-pct">
            {profitQuery.data?.profit_all_percent ?? 0}%
          </p>
        </div>
      </div>

      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
        <p className="mb-4 text-xs uppercase tracking-[0.24em] text-zinc-500">锁</p>
        <div className="space-y-3">
          {(locksQuery.data?.locks ?? []).map((lock) => (
            <div
              className="rounded-xl border border-zinc-800 px-4 py-3 text-sm text-zinc-200"
              data-testid={`bot-lock-row-${lock.id}`}
              key={lock.id}
            >
              {lock.pair} · {lock.reason}
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
