import { useEffect, useMemo, useState } from "react";
import { useParams } from "react-router-dom";

import { ApiError, apiRequest } from "../../lib/api/client";
import { useBotWorkspace } from "../bots/BotDetailPage";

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

const fieldDraftDefaults: Record<string, unknown> = {
  timeframe: "5m",
  minimal_roi: { "0": 0.01 },
  stoploss: -0.1,
  use_exit_signal: true,
  exit_profit_only: false,
  ignore_roi_if_entry_signal: false,
  unfilledtimeout: { entry: 10, exit: 10, unit: "minutes" },
  max_open_trades: 1,
  order_types: { entry: "limit", exit: "limit" },
  order_time_in_force: { entry: "gtc", exit: "gtc" },
  pairlists: [{ method: "StaticPairList" }],
  "exchange.pair_whitelist": ["BTC/USDT"],
  "exchange.pair_blacklist": [],
};

export function RuntimeConfigPage() {
  const { id = "" } = useParams();
  const { bot, runtimeConfig } = useBotWorkspace();
  const [field, setField] = useState("timeframe");
  const [rawJson, setRawJson] = useState(() => buildDraftValue(undefined, "timeframe"));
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

  useEffect(() => {
    setRawJson(buildDraftValue(runtimeConfig, field));
  }, [field, runtimeConfig]);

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
    <div className="space-y-6">
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1.6fr),minmax(320px,1fr)]">
        <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
          <SectionHeader
            description="仅允许编辑白名单字段；切换字段时会优先回填当前运行值。"
            title="运行参数编辑器"
          />

          <div className="grid gap-4 md:grid-cols-[220px,1fr]">
            <label className="text-sm text-zinc-300">
              字段
              <select
                className="mt-1 w-full rounded-2xl border border-zinc-700 bg-zinc-950 px-3 py-2 text-zinc-100"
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
                className="mt-1 min-h-[220px] w-full rounded-2xl border border-zinc-700 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
                data-testid="runtime-config-json-input"
                value={rawJson}
                onChange={(event) => setRawJson(event.target.value)}
              />
            </label>
          </div>

          <div className="mt-4 flex items-center gap-3">
            <button
              className="rounded-2xl bg-zinc-100 px-4 py-2 text-sm font-medium text-zinc-950 disabled:cursor-not-allowed disabled:opacity-60"
              data-testid="runtime-config-submit"
              disabled={!isJsonValid}
              onClick={handleSubmit}
              type="button"
            >
              提交变更
            </button>
            {!isJsonValid ? <span className="text-sm text-amber-300">JSON 格式无效</span> : null}
          </div>

          {Object.entries(fieldErrors).map(([name, message]) => (
            <p className="mt-3 text-sm text-rose-300" data-testid={`field-error-${name}`} key={name} role="alert">
              {message}
            </p>
          ))}
        </section>

        <div className="space-y-6">
          <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
            <SectionHeader description="用于校对本次修改是否符合当前 Bot 上下文。" title="当前运行快照" />
            <dl className="space-y-4 text-sm">
              <MetaRow label="Bot" value={bot?.name ?? "-"} />
              <MetaRow label="模式" value={bot?.mode ?? "-"} />
              <MetaRow label="策略" value={stringValue(runtimeConfig?.strategy) ?? "-"} />
              <MetaRow label="周期" value={stringValue(runtimeConfig?.timeframe) ?? "-"} />
              <MetaRow label="最大开仓" value={formatNumber(runtimeConfig?.max_open_trades)} />
            </dl>
          </section>

          <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
            <SectionHeader description="这些路径不属于运行参数白名单，不能在此页面直接修改。" title="受限字段" />
            <div className="flex flex-wrap gap-2">
              {blockedFields.map((item) => (
                <span
                  className="rounded-full border border-zinc-800 bg-zinc-950/70 px-3 py-1.5 text-sm text-zinc-300"
                  key={item}
                >
                  {item}
                </span>
              ))}
            </div>
          </section>
        </div>
      </div>

      <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
        <SectionHeader description="提交成功后展示 before / after，便于回读验证。" title="变更预览" />

        {diff.length === 0 ? (
          <EmptyState message="尚未生成 diff。提交运行参数变更后会在这里展示差异。" />
        ) : (
          <div className="space-y-3">
            {diff.map((entry) => (
              <article
                className="rounded-2xl border border-zinc-800 bg-zinc-950/60 px-4 py-4 text-sm text-zinc-200"
                data-testid={`config-diff-row-${entry.path}`}
                key={entry.path}
              >
                <div className="font-medium text-zinc-100">{entry.path}</div>
                <div className="mt-3 grid gap-3 md:grid-cols-2">
                  <DiffColumn label="Before" value={entry.before} />
                  <DiffColumn label="After" value={entry.after} />
                </div>
              </article>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

function buildDraftValue(config: Record<string, unknown> | undefined, field: string) {
  const current = readFieldValue(config, field);
  const value = current ?? fieldDraftDefaults[field] ?? "";
  return JSON.stringify(value, null, 2);
}

function readFieldValue(config: Record<string, unknown> | undefined, path: string) {
  let current: unknown = config;

  for (const segment of path.split(".")) {
    if (!current || typeof current !== "object" || Array.isArray(current)) {
      return undefined;
    }

    current = (current as Record<string, unknown>)[segment];
  }

  return current;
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

function DiffColumn({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 px-4 py-3">
      <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">{label}</div>
      <pre className="mt-3 whitespace-pre-wrap break-all font-mono text-xs text-zinc-200">{String(value)}</pre>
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

function formatNumber(value: unknown) {
  return typeof value === "number" ? String(value) : "-";
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
