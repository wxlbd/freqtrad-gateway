import { useQuery } from "@tanstack/react-query";
import { Alert, Card, Col, Descriptions, Empty, Row, Space, Statistic, Tabs, Tag, Typography } from "antd";
import { useParams } from "react-router-dom";

import { ApiError } from "../../lib/api/client";
import { hubApi } from "../../lib/api/resources";
import type { FreqAISummary } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";
import { useBotWorkspace } from "../bots/BotDetailPage";

type JsonRecord = Record<string, unknown>;

export function FreqAIPage() {
  const { id = "" } = useParams();
  const { bot, runtimeConfig } = useBotWorkspace();
  const summaryQuery = useQuery({
    queryKey: ["freqai", id, "summary"],
    queryFn: () => hubApi.getFreqAISummary(id),
    enabled: Boolean(id),
    retry: false,
  });
  const isDisabled = summaryQuery.error instanceof ApiError && summaryQuery.error.code === "FEATURE_NOT_ENABLED";
  const enabled = Boolean(summaryQuery.data?.enabled);
  const details = useFreqAIDetails(id, enabled);

  if (isDisabled) {
    return <DisabledFreqAIState bot={bot?.name ?? id} runtimeConfig={runtimeConfig} />;
  }

  if (summaryQuery.error) {
    return <ErrorState error={summaryQuery.error} onRetry={() => void summaryQuery.refetch()} />;
  }

  return (
    <div className="freqai-page">
      <Row gutter={[16, 16]}>
        <Col xs={24} xl={16}>
          <Card title="FreqAI 条件能力">
            <Tabs items={buildTabs(summaryQuery.data, details)} />
          </Card>
        </Col>
        <Col xs={24} xl={8}>
          <RuntimeContextCard botName={bot?.name ?? "-"} mode={bot?.mode ?? "-"} runtimeConfig={runtimeConfig} />
          <PrerequisitesCard />
        </Col>
      </Row>
    </div>
  );
}

function useFreqAIDetails(botId: string, enabled: boolean) {
  const predictionsQuery = useQuery({
    queryKey: ["freqai", botId, "predictions"],
    queryFn: () => hubApi.getFreqAIPredictions(botId),
    enabled: Boolean(botId && enabled),
    retry: false,
  });
  const trainingQuery = useQuery({
    queryKey: ["freqai", botId, "training"],
    queryFn: () => hubApi.getFreqAITraining(botId),
    enabled: Boolean(botId && enabled),
    retry: false,
  });
  const featuresQuery = useQuery({
    queryKey: ["freqai", botId, "features"],
    queryFn: () => hubApi.getFreqAIFeatures(botId),
    enabled: Boolean(botId && enabled),
    retry: false,
  });

  return { featuresQuery, predictionsQuery, trainingQuery };
}

function buildTabs(
  summary: FreqAISummary | undefined,
  details: ReturnType<typeof useFreqAIDetails>,
) {
  return [
    { key: "summary", label: "摘要", children: <SummaryPanel summary={summary} /> },
    {
      key: "predictions",
      label: "预测",
      forceRender: true,
      children: <JsonPanel data={details.predictionsQuery.data} emptyText="暂无预测观测" />,
    },
    {
      key: "training",
      label: "训练",
      forceRender: true,
      children: <JsonPanel data={details.trainingQuery.data} emptyText="暂无训练状态" />,
    },
    {
      key: "features",
      label: "特征",
      forceRender: true,
      children: <FeaturesPanel columns={details.featuresQuery.data?.feature_columns ?? []} />,
    },
  ];
}

function SummaryPanel({ summary }: { summary?: FreqAISummary }) {
  return (
    <Row gutter={[16, 16]}>
      <Col xs={24} md={8}>
        <Card data-testid="freqai-live-retrain-hours" size="small">
          <Statistic
            title="Live Retrain Hours"
            value={summary?.live_retrain_hours ?? "-"}
          />
        </Card>
      </Col>
      <Col xs={24} md={8}>
        <Card data-testid="freqai-identifier" size="small">
          <Statistic
            title="Identifier"
            value={summary?.identifier ?? "-"}
          />
        </Card>
      </Col>
      <Col xs={24} md={8}>
        <Card size="small" title="Target Columns">
          <TagList columns={summary?.target_columns ?? []} testIdPrefix="freqai-target-column" />
        </Card>
      </Col>
    </Row>
  );
}

function FeaturesPanel({ columns }: { columns: string[] }) {
  return (
    <Card size="small" title="Feature Columns">
      <TagList columns={columns} emptyText="后端未返回特征列" testIdPrefix="freqai-feature-column" />
    </Card>
  );
}

function JsonPanel({ data, emptyText }: { data?: JsonRecord; emptyText: string }) {
  if (!data || Object.keys(data).length === 0) {
    return <Empty description={emptyText} />;
  }

  return (
    <pre className="freqai-json-panel">
      {JSON.stringify(data, null, 2)}
    </pre>
  );
}

function RuntimeContextCard({
  botName,
  mode,
  runtimeConfig,
}: {
  botName: string;
  mode: string;
  runtimeConfig?: Record<string, unknown>;
}) {
  return (
    <Card className="freqai-side-card" title="运行上下文">
      <Descriptions
        column={1}
        items={[
          { key: "bot", label: "Bot", children: botName },
          { key: "mode", label: "模式", children: mode },
          { key: "strategy", label: "策略", children: stringValue(runtimeConfig?.strategy) ?? "-" },
          { key: "timeframe", label: "周期", children: stringValue(runtimeConfig?.timeframe) ?? "-" },
        ]}
      />
    </Card>
  );
}

function DisabledFreqAIState({
  bot,
  runtimeConfig,
}: {
  bot: string;
  runtimeConfig?: Record<string, unknown>;
}) {
  return (
    <div className="freqai-page">
      <Row gutter={[16, 16]}>
        <Col xs={24} xl={16}>
          <Alert
            data-testid="freqai-empty"
            description="本 Bot 未启用 FreqAI"
            showIcon
            title="FreqAI 不可用"
            type="warning"
          />
          <PrerequisitesCard />
        </Col>
        <Col xs={24} xl={8}>
          <RuntimeContextCard botName={bot} mode="-" runtimeConfig={runtimeConfig} />
        </Col>
      </Row>
    </div>
  );
}

function PrerequisitesCard() {
  return (
    <Card className="freqai-side-card" title="启用前提">
      <Space wrap>
        <Tag>freqai.enabled=true</Tag>
        <Tag>self.freqai.start(...)</Tag>
        <Tag>%%*</Tag>
      </Space>
    </Card>
  );
}

function TagList({
  columns,
  emptyText = "暂无列",
  testIdPrefix,
}: {
  columns: string[];
  emptyText?: string;
  testIdPrefix: string;
}) {
  if (columns.length === 0) {
    return <Typography.Text type="secondary">{emptyText}</Typography.Text>;
  }

  return (
    <Space wrap>
      {columns.map((column, index) => (
        <Tag data-testid={`${testIdPrefix}-${index}`} key={`${column}-${index}`}>
          {column}
        </Tag>
      ))}
    </Space>
  );
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
