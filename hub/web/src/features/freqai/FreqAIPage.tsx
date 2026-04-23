import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router-dom";

import { ApiError, apiRequest } from "../../lib/api/client";

type Capability = {
  enabled: boolean;
  live_retrain_hours: number;
  identifier: string;
  target_columns: string[];
};

export function FreqAIPage() {
  const { id = "" } = useParams();
  const query = useQuery({
    queryKey: ["freqai", id],
    queryFn: () => apiRequest<Capability>(`/bots/${id}/freqai/summary`),
    retry: false,
  });

  if (query.error instanceof ApiError && query.error.code === "FEATURE_NOT_ENABLED") {
    return (
      <div
        className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-6 text-sm text-zinc-300"
        data-testid="freqai-empty"
      >
        本 Bot 未启用 FreqAI
      </div>
    );
  }

  const capability = query.data;

  return (
    <section className="space-y-4">
      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
        <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">
          Live Retrain Hours
        </div>
        <div
          className="mt-3 text-xl font-semibold text-zinc-100"
          data-testid="freqai-live-retrain-hours"
        >
          {capability?.live_retrain_hours ?? "-"}
        </div>
      </div>

      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
        <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">
          Identifier
        </div>
        <div
          className="mt-3 text-xl font-semibold text-zinc-100"
          data-testid="freqai-identifier"
        >
          {capability?.identifier ?? "-"}
        </div>
      </div>

      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
        <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">
          Target Columns
        </div>
        <div className="mt-3 flex flex-wrap gap-2">
          {(capability?.target_columns ?? []).map((column, index) => (
            <span
              className="rounded-full border border-zinc-700 px-3 py-1 text-sm text-zinc-100"
              data-testid={`freqai-target-column-${index}`}
              key={column}
            >
              {column}
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}
