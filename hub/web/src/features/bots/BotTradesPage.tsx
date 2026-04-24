import { Card, Empty, Table, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { HTMLAttributes } from "react";

import type { TradeStatus } from "../../lib/api/types";
import type { WSClientLike } from "./BotDetailPage";
import { useBotWorkspace } from "./BotDetailPage";

export function BotTradesPage({ wsClient: _wsClient }: { wsClient?: WSClientLike } = {}) {
  const { trades } = useBotWorkspace();

  return (
    <Card
      data-testid="bot-trades-table"
      title="开放交易明细"
      extra={<Typography.Text type="secondary">仓位、成本与浮盈状态</Typography.Text>}
    >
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

const tradeColumns: ColumnsType<TradeStatus> = [
  { title: "交易 ID", dataIndex: "trade_id" },
  { title: "交易对", dataIndex: "pair" },
  { title: "仓位", dataIndex: "amount", render: formatDecimal },
  { title: "开仓价", dataIndex: "open_rate", render: formatDecimal },
  { title: "浮盈%", dataIndex: "profit_pct", render: formatPercent },
];

function formatDecimal(value?: number) {
  return typeof value === "number" ? value.toFixed(4) : "-";
}

function formatPercent(value?: number) {
  return typeof value === "number" ? `${value}%` : "-";
}
