import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router-dom";

import { ApiError, apiRequest } from "../../lib/api/client";
import { useBotWorkspace } from "../bots/BotDetailPage";

type Capability = {
  enabled: boolean;
  live_retrain_hours: number;
  identifier: string;
  target_columns: string[];
};

export function FreqAIPage() {
  const { id = "" } = useParams();
  const { bot, runtimeConfig } = useBotWorkspace();
  const query = useQuery({
    queryKey: ["freqai", id],
    queryFn: () => apiRequest<Capability>(`/bots/${id}/freqai/summary`),
    retry: false,
  });

  const capability = query.data;
  const isDisabled = query.error instanceof ApiError && query.error.code === "FEATURE_NOT_ENABLED";

  return (
    <div className="space-y-6">
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1.5fr),minmax(320px,1fr)]">
        <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
          <SectionHeader
            description="FreqAI 属于条件能力，只有在策略和配置同时满足前置条件时才会暴露完整观测。"
            title="FreqAI 实验室"
          />

          {isDisabled ? (
            <div
              className="rounded-2xl border border-zinc-800 bg-zinc-950/60 p-5 text-sm text-zinc-300"
              data-testid="freqai-empty"
            >
              本 Bot 未启用 FreqAI
            </div>
          ) : (
            <div className="grid gap-4 md:grid-cols-3">
              <MetricCard label="Live Retrain Hours">
                <span data-testid="freqai-live-retrain-hours">{capability?.live_retrain_hours ?? "-"}</span>
              </MetricCard>
              <MetricCard label="Identifier">
                <span data-testid="freqai-identifier">{capability?.identifier ?? "-"}</span>
              </MetricCard>
              <MetricCard label="Target Columns">
                <div className="mt-1 flex flex-wrap gap-2">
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
              </MetricCard>
            </div>
          )}
        </section>

        <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
          <SectionHeader description="用于判断当前 Bot 是否满足 FreqAI 的启用上下文。" title="运行上下文" />
          <dl className="space-y-4 text-sm">
            <MetaRow label="Bot" value={bot?.name ?? "-"} />
            <MetaRow label="模式" value={bot?.mode ?? "-"} />
            <MetaRow label="策略" value={stringValue(runtimeConfig?.strategy) ?? "-"} />
            <MetaRow label="周期" value={stringValue(runtimeConfig?.timeframe) ?? "-"} />
          </dl>
        </section>
      </div>

      <section className="rounded-[28px] border border-zinc-800 bg-zinc-900/70 p-6">
        <SectionHeader description="设计文档要求条件能力必须明确显示前置条件，不能只给一个空白页。" title="启用前提" />
        <div className="grid gap-3 md:grid-cols-3">
          <PrerequisiteCard
            hint="Bot 配置需要显式打开 FreqAI 主开关。"
            value="freqai.enabled=true"
          />
          <PrerequisiteCard
            hint="目标策略必须真正调用 FreqAI，而不只是保留配置。"
            value="self.freqai.start(...)"
          />
          <PrerequisiteCard
            hint="只有在策略显式使用特征绘图列时，才展示相关图形与特征视图。"
            value="%%*"
          />
        </div>
      </section>
    </div>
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

function MetricCard({
  children,
  label,
}: {
  children: React.ReactNode;
  label: string;
}) {
  return (
    <article className="rounded-2xl border border-zinc-800 bg-zinc-950/60 p-4">
      <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">{label}</div>
      <div className="mt-3 text-xl font-semibold text-zinc-100">{children}</div>
    </article>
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

function PrerequisiteCard({ hint, value }: { hint: string; value: string }) {
  return (
    <article className="rounded-2xl border border-zinc-800 bg-zinc-950/60 p-4">
      <code className="font-mono text-sm text-zinc-100">{value}</code>
      <p className="mt-3 text-sm text-zinc-400">{hint}</p>
    </article>
  );
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
