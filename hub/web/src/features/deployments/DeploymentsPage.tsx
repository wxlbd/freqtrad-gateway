import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router-dom";

import { apiRequest } from "../../lib/api/client";

type DeploymentRow = {
  deployment_id: string;
  target_bot?: string;
  target_bot_id?: string;
  launch_manifest_id: string;
  drift_status: string;
  created_at: string;
  created_by: string;
};

export function DeploymentsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const mode =
    searchParams.get("mode") === "live" ? "live" : "dry_run";
  const navigate = useNavigate();
  const query = useQuery({
    queryKey: ["deployments", mode],
    queryFn: () => apiRequest<DeploymentRow[]>(`/deployments?mode=${mode}`),
  });

  const rows = query.data ?? [];

  return (
    <section className="space-y-4">
      <div className="flex gap-3">
        <button
          className="rounded-lg border border-zinc-700 px-4 py-2 text-sm text-zinc-100"
          data-testid="deployments-tab-dry-run"
          onClick={() => setSearchParams({ mode: "dry_run" })}
          type="button"
        >
          dry_run
        </button>
        <button
          className="rounded-lg border border-zinc-700 px-4 py-2 text-sm text-zinc-100"
          data-testid="deployments-tab-live"
          onClick={() => setSearchParams({ mode: "live" })}
          type="button"
        >
          live
        </button>
      </div>

      {rows.length === 0 ? (
        <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-6 text-sm text-zinc-300" data-testid="deployments-empty">
          暂无部署记录
        </div>
      ) : (
        <div className="overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-900/70">
          <table className="min-w-full border-collapse text-sm">
            <thead className="bg-zinc-900 text-zinc-400">
              <tr>
                <th className="px-4 py-3 text-left font-medium">Deployment</th>
                <th className="px-4 py-3 text-left font-medium">Bot</th>
                <th className="px-4 py-3 text-left font-medium">Manifest</th>
                <th className="px-4 py-3 text-left font-medium">Drift</th>
                <th className="px-4 py-3 text-left font-medium">Created</th>
                <th className="px-4 py-3 text-left font-medium">By</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr
                  className="cursor-pointer border-t border-zinc-800 text-zinc-200 hover:bg-zinc-800/40"
                  data-testid={`deployment-row-${row.deployment_id}`}
                  key={row.deployment_id}
                  onClick={() => navigate(`/deployments/${row.deployment_id}`)}
                >
                  <td className="px-4 py-3">{row.deployment_id}</td>
                  <td className="px-4 py-3">{row.target_bot ?? row.target_bot_id ?? "-"}</td>
                  <td className="px-4 py-3">{row.launch_manifest_id}</td>
                  <td className="px-4 py-3">{row.drift_status}</td>
                  <td className="px-4 py-3">{row.created_at}</td>
                  <td className="px-4 py-3">{row.created_by}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
