import { useQuery } from "@tanstack/react-query";
import { Card, Descriptions, Space, Tag, Typography } from "antd";
import { useParams } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { DataSnapshot } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";

export function DataSnapshotDetailPage() {
  const { id = "" } = useParams();
  const query = useQuery({
    queryKey: ["data-snapshot", id],
    queryFn: () => hubApi.getDataSnapshot(id),
    enabled: Boolean(id),
  });

  if (query.error) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  return (
    <Card loading={query.isLoading} title="数据快照详情">
      <SnapshotDescriptions snapshot={query.data} />
    </Card>
  );
}

function SnapshotDescriptions({ snapshot }: { snapshot?: DataSnapshot }) {
  return (
    <Descriptions
      column={1}
      items={[
        { key: "id", label: "ID", children: <Value testId="data-snapshot-id" value={snapshot?.id} /> },
        { key: "status", label: "状态", children: <Status value={snapshot?.status} /> },
        { key: "exchange", label: "交易所", children: snapshot?.exchange ?? "-" },
        { key: "mode", label: "模式", children: snapshot?.trading_mode ?? "-" },
        { key: "timeframes", label: "周期", children: <TagList values={snapshot?.timeframes} /> },
        { key: "candle_types", label: "K 线类型", children: <TagList values={snapshot?.candle_types} /> },
        { key: "timerange", label: "区间", children: snapshot?.timerange ?? "-" },
        { key: "pairlist", label: "Pairlist", children: snapshot?.pairlist_snapshot_id ?? "-" },
        { key: "buffer", label: "启动缓冲", children: snapshot?.startup_buffer_candles ?? "-" },
        { key: "datadir", label: "数据目录", children: <Typography.Text code>{snapshot?.datadir_ref ?? "-"}</Typography.Text> },
      ]}
    />
  );
}

function Status({ value }: { value?: string }) {
  return (
    <Tag color={value === "ready" ? "green" : "gold"} data-testid="data-snapshot-status">
      {value ?? "-"}
    </Tag>
  );
}

function TagList({ values }: { values?: string[] }) {
  return (
    <Space wrap>
      {(values ?? []).map((value) => (
        <Tag key={value}>{value}</Tag>
      ))}
    </Space>
  );
}

function Value({ testId, value }: { testId: string; value?: string }) {
  return <span data-testid={testId}>{value ?? "-"}</span>;
}
