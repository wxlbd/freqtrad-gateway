import { useQuery } from "@tanstack/react-query";
import { Card, Col, Empty, Row, Space, Statistic, Table, Timeline, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { HTMLAttributes } from "react";
import { useNavigate } from "react-router-dom";

import { apiRequest } from "../../lib/api/client";
import { hubApi } from "../../lib/api/resources";
import type { Bot } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";
import { StatusTag } from "../../shared/status/StatusTag";

type AggregateOpenTrades = {
  total: number;
};

type AggregateProfit = {
  profit_pct?: number;
  total_profit_pct?: number;
};

const botColumns: ColumnsType<Bot> = [
  { title: "名称", dataIndex: "name" },
  { title: "模式", dataIndex: "mode" },
  {
    title: "状态",
    dataIndex: "state",
    render: (value: string) => <StatusTag status={value} />,
  },
  { title: "版本", dataIndex: "version", render: (value?: string) => value ?? "-" },
];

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
    queryFn: hubApi.listBots,
    refetchInterval: 30_000,
  });
  const error = openTradesQuery.error ?? profitQuery.error ?? botsQuery.error;

  if (error) {
    return <ErrorState error={error} onRetry={() => void refetchDashboard()} />;
  }

  function refetchDashboard() {
    void openTradesQuery.refetch();
    void profitQuery.refetch();
    void botsQuery.refetch();
  }

  return (
    <section className="dashboard-page" data-testid="dashboard-page">
      <DashboardHeader />
      <DashboardKpis
        openTrades={openTradesQuery.data?.total ?? 0}
        profitPct={profitQuery.data?.profit_pct ?? profitQuery.data?.total_profit_pct ?? 0}
      />
      <Row gutter={[16, 16]}>
        <Col xs={24} xl={16}>
          <BotsTable bots={botsQuery.data ?? []} loading={botsQuery.isLoading} navigate={navigate} />
        </Col>
        <Col xs={24} xl={8}>
          <StateTimeline bots={botsQuery.data ?? []} loading={botsQuery.isLoading} />
        </Col>
      </Row>
    </section>
  );
}

function DashboardHeader() {
  return (
    <Space className="page-heading" orientation="vertical" size={4}>
      <Typography.Title level={2}>工作台概览</Typography.Title>
      <Typography.Text type="secondary">聚合交易、收益与 Bot 运行状态</Typography.Text>
    </Space>
  );
}

function DashboardKpis({ openTrades, profitPct }: { openTrades: number; profitPct: number }) {
  return (
    <Row gutter={[16, 16]}>
      <Col xs={24} md={12}>
        <KpiCard testId="aggregate-open-trades" title="总开放交易" value={openTrades} />
      </Col>
      <Col xs={24} md={12}>
        <KpiCard
          suffix="%"
          testId="aggregate-profit-pct"
          title="总收益"
          value={profitPct}
        />
      </Col>
    </Row>
  );
}

function KpiCard({
  precision,
  suffix = "",
  testId,
  title,
  value,
}: {
  precision?: number;
  suffix?: string;
  testId: string;
  title: string;
  value: number;
}) {
  return (
    <Card className="dashboard-kpi-card" data-testid={testId}>
      <Statistic precision={precision} suffix={suffix} title={title} value={value} />
    </Card>
  );
}

function BotsTable({
  bots,
  loading,
  navigate,
}: {
  bots: Bot[];
  loading: boolean;
  navigate: (path: string) => void;
}) {
  return (
    <Card title="Bot 状态">
      <Table<Bot>
        aria-label="Bot 状态"
        columns={botColumns}
        dataSource={bots}
        loading={loading}
        pagination={false}
        rowKey="id"
        onRow={(bot) =>
          ({
            "data-testid": `bot-row-${bot.id}`,
            onClick: () => navigate(`/bots/${bot.id}/overview`),
          }) as HTMLAttributes<HTMLElement>
        }
      />
    </Card>
  );
}

function StateTimeline({ bots, loading }: { bots: Bot[]; loading: boolean }) {
  const items = bots.slice(0, 6).map((bot) => ({
    color: timelineColor(bot.state),
    content: (
      <Space>
        <StatusTag status={bot.state} />
        <Typography.Text>{bot.name}</Typography.Text>
      </Space>
    ),
  }));

  return (
    <Card loading={loading} title="状态巡检">
      {items.length > 0 ? <Timeline items={items} /> : <Empty description="暂无 Bot 状态" />}
    </Card>
  );
}

function timelineColor(state: string) {
  if (state === "online" || state === "running") {
    return "green";
  }

  if (state === "degraded" || state === "queued") {
    return "gold";
  }

  if (state === "offline" || state === "failed" || state === "auth_expired") {
    return "red";
  }

  return "gray";
}
