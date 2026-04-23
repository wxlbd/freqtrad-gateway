import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";

import { apiRequest } from "../../lib/api/client";

type BacktestRow = {
  task_id: string;
  strategy: string;
  status: string;
  publishable: boolean;
};

export function BacktestsPage() {
  const navigate = useNavigate();
  const query = useQuery({
    queryKey: ["backtests"],
    queryFn: () => apiRequest<BacktestRow[]>("/backtests"),
  });

  const items = query.data ?? [];

  if (items.length === 0) {
    return (
      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-6 text-sm text-zinc-300" data-testid="backtest-empty">
        暂无回测任务
      </div>
    );
  }

  return (
    <div className="overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-900/70">
      <table className="min-w-full border-collapse text-sm">
        <thead className="bg-zinc-900 text-zinc-400">
          <tr>
            <th className="px-4 py-3 text-left font-medium">Task</th>
            <th className="px-4 py-3 text-left font-medium">Strategy</th>
            <th className="px-4 py-3 text-left font-medium">Status</th>
            <th className="px-4 py-3 text-left font-medium">Publishable</th>
          </tr>
        </thead>
        <tbody>
          {items.map((item) => (
            <tr
              className="cursor-pointer border-t border-zinc-800 text-zinc-200 hover:bg-zinc-800/40"
              data-testid={`backtest-row-${item.task_id}`}
              key={item.task_id}
              onClick={() => navigate(`/backtests/${item.task_id}`)}
            >
              <td className="px-4 py-3">{item.task_id}</td>
              <td className="px-4 py-3">{item.strategy}</td>
              <td className="px-4 py-3" data-testid={`backtest-status-${item.task_id}`}>
                {item.status}
              </td>
              <td className="px-4 py-3">{item.publishable ? "yes" : "no"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
