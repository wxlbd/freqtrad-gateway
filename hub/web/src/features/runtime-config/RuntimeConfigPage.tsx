import { useMemo, useState } from "react";
import { useParams } from "react-router-dom";

import { ApiError, apiRequest } from "../../lib/api/client";

type DiffEntry = {
  path: string;
  before: string;
  after: string;
};

const allowedFields = [
  "timeframe",
  "minimal_roi",
  "stoploss",
  "use_exit_signal",
  "exit_profit_only",
  "ignore_roi_if_entry_signal",
  "unfilledtimeout",
  "max_open_trades",
  "order_types",
  "order_time_in_force",
  "pairlists",
  "exchange.pair_whitelist",
  "exchange.pair_blacklist",
];

const blockedFields = ["informative_pairs", "populate_entry_trend", "freqai.enabled"];

export function RuntimeConfigPage() {
  const { id = "" } = useParams();
  const [field, setField] = useState("timeframe");
  const [rawJson, setRawJson] = useState('"5m"');
  const [diff, setDiff] = useState<DiffEntry[]>([]);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const isJsonValid = useMemo(() => {
    try {
      JSON.parse(rawJson);
      return true;
    } catch {
      return false;
    }
  }, [rawJson]);

  async function handleSubmit() {
    setFieldErrors({});

    try {
      const response = await apiRequest<{ diff: DiffEntry[] }>(
        `/bots/${id}/config/runtime`,
        {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
            "Idempotency-Key":
              globalThis.crypto?.randomUUID?.() ?? `runtime-config-${id}-${field}`,
          },
          body: JSON.stringify({
            patches: [{ path: field, value: JSON.parse(rawJson) }],
          }),
        },
      );

      setDiff(response.diff);
    } catch (error) {
      if (error instanceof ApiError) {
        const details = error.details as { field?: string } | undefined;

        if (details?.field) {
          setFieldErrors({ [details.field]: `${details.field} 校验失败` });
        }
      }
    }
  }

  return (
    <section className="space-y-6">
      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
        <div className="grid gap-4 md:grid-cols-[220px,1fr]">
          <label className="text-sm text-zinc-300">
            字段
            <select
              className="mt-1 w-full rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 text-zinc-100"
              data-testid="runtime-config-field-select"
              value={field}
              onChange={(event) => setField(event.target.value)}
            >
              {allowedFields.map((item) => (
                <option key={item} value={item}>
                  {item}
                </option>
              ))}
              {blockedFields.map((item) => (
                <option disabled key={item} value={item}>
                  {item}
                </option>
              ))}
            </select>
          </label>

          <label className="text-sm text-zinc-300">
            JSON 值
            <textarea
              className="mt-1 min-h-[180px] w-full rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
              data-testid="runtime-config-json-input"
              value={rawJson}
              onChange={(event) => setRawJson(event.target.value)}
            />
          </label>
        </div>

        <div className="mt-4 flex items-center gap-3">
          <button
            className="rounded-lg bg-zinc-100 px-4 py-2 text-sm font-medium text-zinc-950 disabled:cursor-not-allowed disabled:opacity-60"
            data-testid="runtime-config-submit"
            disabled={!isJsonValid}
            onClick={handleSubmit}
            type="button"
          >
            提交
          </button>
          {!isJsonValid ? <span className="text-sm text-amber-300">JSON 格式无效</span> : null}
        </div>

        {Object.entries(fieldErrors).map(([name, message]) => (
          <p className="mt-3 text-sm text-rose-300" data-testid={`field-error-${name}`} key={name} role="alert">
            {message}
          </p>
        ))}
      </div>

      <div className="space-y-3">
        {diff.map((entry) => (
          <div
            className="rounded-xl border border-zinc-800 bg-zinc-900/70 px-4 py-3 text-sm text-zinc-200"
            data-testid={`config-diff-row-${entry.path}`}
            key={entry.path}
          >
            <div className="font-medium text-zinc-100">{entry.path}</div>
            <div className="mt-2 text-zinc-400">{String(entry.before)}</div>
            <div className="text-zinc-100">{String(entry.after)}</div>
          </div>
        ))}
      </div>
    </section>
  );
}
