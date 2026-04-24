import { Card, Col, Descriptions, Empty, Row, Statistic, Table, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { HTMLAttributes } from "react";

import type { Lock, TradeStatus } from "../../lib/api/types";
import type { WSClientLike } from "./BotDetailPage";
import { useBotWorkspace } from "./BotDetailPage";

export function BotOverviewPage({ wsClient: _wsClient }: { wsClient?: WSClientLike } = {}) {
  const { authExpired, bot, locks, profit, runtimeConfig, trades } = useBotWorkspace();
  const runtimeState = authExpired ? "expired" : stringValue(runtimeConfig?.state ?? runtimeConfig?.runmode) ?? "unknown";
  const strategy = stringValue(runtimeConfig?.strategy) ?? "-";
  const timeframe = stringValue(runtimeConfig?.timeframe) ?? "-";
  const maxOpenTrades = numberValue(runtimeConfig?.max_open_trades);

  return (
    <div className="bot-overview-page">
      <Row gutter={[16, 16]}>
        <Col xs={24} md={12} xl={6}>
          <KpiCard testId="bot-runtime-state" title="运行态" value={runtimeState} />
        </Col>
        <Col xs={24} md={12} xl={6}>
          <KpiCard suffix={` / ${maxOpenTrades}`} testId="bot-open-trades" title="开放交易" value={trades.length} />
        </Col>
        <Col xs={24} md={12} xl={6}>
          <KpiCard suffix="%" testId="bot-profit-pct" title="收益" value={profit?.profit_all_percent ?? "-"} />
        </Col>
        <Col xs={24} md={12} xl={6}>
          <StrategyCard mode={bot?.mode ?? "-"} strategy={strategy} timeframe={timeframe} />
        </Col>
      </Row>

      <Row gutter={[16, 16]}>
        <Col xs={24} xl={16}>
          <OpenTradesTable trades={trades} />
        </Col>
        <Col xs={24} xl={8}>
          <RuntimeSnapshot
            maxOpenTrades={maxOpenTrades}
            mode={bot?.mode ?? "-"}
            strategy={strategy}
            timeframe={timeframe}
          />
          <LocksTable locks={locks} />
        </Col>
      </Row>
    </div>
  );
}

function KpiCard({
  suffix,
  testId,
  title,
  value,
}: {
  suffix?: string;
  testId: string;
  title: string;
  value: number | string;
}) {
  return (
    <Card data-testid={testId}>
      <Statistic suffix={suffix} title={title} value={value} />
    </Card>
  );
}

function StrategyCard({
  mode,
  strategy,
  timeframe,
}: {
  mode: string;
  strategy: string;
  timeframe: string;
}) {
  return (
    <Card>
      <Statistic styles={{ content: { fontSize: 16 } }} title="策略基线" value={strategy} />
      <Typography.Text type="secondary">{`${timeframe} / ${mode}`}</Typography.Text>
    </Card>
  );
}

function OpenTradesTable({ trades }: { trades: TradeStatus[] }) {
  return (
    <Card title="开放交易">
      <Table<TradeStatus>
        columns={tradeColumns}
        dataSource={trades}
        locale={{ emptyText: <Empty description="当前没有开放交易" /> }}
        pagination={false}
        rowKey="trade_id"
        onRow={(trade) =>
          ({
            "data-testid": `bot-trade-row-${trade.trade_id}`,
          }) as HTMLAttributes<HTMLElement>
        }
      />
    </Card>
  );
}

function RuntimeSnapshot({
  maxOpenTrades,
  mode,
  strategy,
  timeframe,
}: {
  maxOpenTrades: string;
  mode: string;
  strategy: string;
  timeframe: string;
}) {
  return (
    <Card className="bot-side-card" title="运行概览">
      <Descriptions
        column={1}
        items={[
          { key: "mode", label: "模式", children: mode },
          { key: "strategy", label: "策略", children: strategy },
          { key: "timeframe", label: "周期", children: timeframe },
          { key: "max", label: "最大开仓", children: maxOpenTrades },
        ]}
      />
    </Card>
  );
}

function LocksTable({ locks }: { locks: Lock[] }) {
  return (
    <Card className="bot-side-card" title="锁状态">
      <Table<Lock>
        columns={lockColumns}
        dataSource={locks}
        locale={{ emptyText: <Empty description="当前没有锁记录" /> }}
        pagination={false}
        rowKey={(lock) => lock.id ?? `${lock.pair}-${lock.reason}`}
        size="small"
        onRow={(lock, index) =>
          ({
            "data-testid": `bot-lock-row-${lock.id ?? index}`,
          }) as HTMLAttributes<HTMLElement>
        }
      />
    </Card>
  );
}

const tradeColumns: ColumnsType<TradeStatus> = [
  { title: "交易 ID", dataIndex: "trade_id" },
  { title: "交易对", dataIndex: "pair" },
  { title: "仓位", dataIndex: "amount", render: formatDecimal },
  { title: "开仓价", dataIndex: "open_rate", render: formatDecimal },
  { title: "浮盈%", dataIndex: "profit_pct", render: formatPercent },
];

const lockColumns: ColumnsType<Lock> = [
  { title: "交易对", dataIndex: "pair" },
  { title: "原因", dataIndex: "reason" },
];

function formatDecimal(value?: number) {
  return typeof value === "number" ? value.toFixed(4) : "-";
}

function formatPercent(value?: number) {
  return typeof value === "number" ? `${value}%` : "-";
}

function numberValue(value: unknown) {
  return typeof value === "number" ? String(value) : "-";
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
