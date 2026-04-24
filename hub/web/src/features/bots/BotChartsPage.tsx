import { useQuery } from "@tanstack/react-query";
import { Alert, Card, Col, Empty, Row, Space, Statistic, Timeline, Typography } from "antd";
import { CartesianGrid, Line, LineChart, Tooltip, XAxis, YAxis } from "recharts";

import { apiRequest } from "../../lib/api/client";
import type { Envelope } from "../../lib/ws/client";
import type { WSClientLike } from "./BotDetailPage";
import { useBotWorkspace } from "./BotDetailPage";

type Candle = [number, number, number, number, number, number];

type CandleResponse = {
  pair: string;
  timeframe: string;
  candles: Candle[];
};

type ChartPoint = {
  time: string;
  close: number;
};

export function BotChartsPage({ wsClient: _wsClient }: { wsClient?: WSClientLike } = {}) {
  const { botId, events, runtimeConfig, trades } = useBotWorkspace();
  const pair = trades[0]?.pair ?? "";
  const timeframe = stringValue(runtimeConfig?.timeframe) ?? "";
  const candlesQuery = useQuery({
    queryKey: ["bot", botId, "candles", pair, timeframe],
    queryFn: () => fetchCandles(botId, pair, timeframe),
    enabled: Boolean(botId && pair && timeframe),
    retry: false,
  });
  const candles = candlesQuery.data?.candles ?? [];
  const chartData = candles.map(toChartPoint);

  return (
    <Row gutter={[16, 16]}>
      <Col xs={24} xl={16}>
        <ChartCard chartData={chartData} pair={pair} timeframe={timeframe} />
      </Col>
      <Col xs={24} xl={8}>
        <EventsCard events={events} />
      </Col>
    </Row>
  );
}

function ChartCard({
  chartData,
  pair,
  timeframe,
}: {
  chartData: ChartPoint[];
  pair: string;
  timeframe: string;
}) {
  return (
    <Card
      title="运行时 K 线"
      extra={<Typography.Text type="secondary">{`${pair || "-"} / ${timeframe || "-"}`}</Typography.Text>}
    >
      {!pair || !timeframe ? <MissingChartInputs /> : <CandlesChart chartData={chartData} />}
    </Card>
  );
}

function CandlesChart({ chartData }: { chartData: ChartPoint[] }) {
  if (chartData.length === 0) {
    return (
      <div className="bot-chart-empty" data-testid="bot-candles-chart">
        <Empty description="暂无 K 线数据" />
      </div>
    );
  }

  return (
    <div className="bot-candles-chart" data-testid="bot-candles-chart">
      <LineChart data={chartData} height={260} margin={{ bottom: 8, left: 8, right: 16, top: 16 }} width={720}>
        <CartesianGrid stroke="#e5e7eb" strokeDasharray="4 4" />
        <XAxis dataKey="time" minTickGap={24} />
        <YAxis domain={["dataMin", "dataMax"]} width={72} />
        <Tooltip />
        <Line dataKey="close" dot={false} stroke="#1677ff" strokeWidth={2} type="monotone" />
      </LineChart>
      <Row gutter={[16, 16]}>
        <Col xs={24} md={8}>
          <StatisticCard title="最近收盘" value={lastClose(chartData)} />
        </Col>
        <Col xs={24} md={8}>
          <StatisticCard title="区间最低" value={rangeClose(chartData, "low")} />
        </Col>
        <Col xs={24} md={8}>
          <StatisticCard title="区间最高" value={rangeClose(chartData, "high")} />
        </Col>
      </Row>
    </div>
  );
}

function EventsCard({ events }: { events: Envelope[] }) {
  const items = events.map((event) => ({
    color: eventColor(event.type),
    content: (
      <div data-testid={`bot-event-row-${event.event_id}`}>
        <Space className="bot-event-header">
          <Typography.Text strong>{event.type}</Typography.Text>
          <Typography.Text type="secondary">{event.ts}</Typography.Text>
        </Space>
        <Typography.Paragraph>{describeEvent(event.data)}</Typography.Paragraph>
      </div>
    ),
  }));

  return (
    <Card title="实时事件">
      {items.length > 0 ? <Timeline items={items} /> : <Empty description="当前没有新的事件流入" />}
    </Card>
  );
}

function MissingChartInputs() {
  return (
    <Alert
      showIcon
      title="当前无法推导图表参数"
      description="需要存在开放交易且运行配置中包含 timeframe。"
      type="warning"
    />
  );
}

function StatisticCard({ title, value }: { title: string; value: string }) {
  return (
    <Card size="small">
      <Statistic title={title} value={value} />
    </Card>
  );
}

function fetchCandles(botId: string, pair: string, timeframe: string) {
  const encodedPair = encodeURIComponent(pair);
  const encodedTimeframe = encodeURIComponent(timeframe);
  return apiRequest<CandleResponse>(
    `/bots/${botId}/candles?pair=${encodedPair}&timeframe=${encodedTimeframe}&limit=48`,
  );
}

function toChartPoint(candle: Candle): ChartPoint {
  return {
    time: new Date(candle[0]).toISOString().slice(11, 16),
    close: Number(candle[4]),
  };
}

function lastClose(chartData: ChartPoint[]) {
  const value = chartData.at(-1)?.close;
  return formatNumber(value);
}

function rangeClose(chartData: ChartPoint[], range: "high" | "low") {
  const closes = chartData.map((point) => point.close);
  const value = range === "high" ? Math.max(...closes) : Math.min(...closes);
  return formatNumber(value);
}

function describeEvent(data: unknown) {
  if (!data || typeof data !== "object") {
    return "无附加数据";
  }

  const record = data as Record<string, unknown>;
  const pair = typeof record.pair === "string" ? record.pair : undefined;
  const side = typeof record.side === "string" ? record.side : undefined;

  if (pair && side) {
    return `${pair} / ${side}`;
  }

  return pair ?? JSON.stringify(data);
}

function eventColor(type: string) {
  if (type === "entry") {
    return "green";
  }

  if (type === "exit") {
    return "blue";
  }

  return "gray";
}

function formatNumber(value?: number) {
  return typeof value === "number" && Number.isFinite(value) ? value.toFixed(2) : "-";
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
