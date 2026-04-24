import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Card, Descriptions, Drawer, Form, Input, InputNumber, Select, Space, Table, Tabs, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { HTMLAttributes } from "react";
import { useState } from "react";
import { useNavigate } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { DataSnapshot, PairlistSnapshot } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";

type CreateSnapshotForm = {
  candle_types: string[];
  datadir_ref: string;
  exchange: string;
  pairlist_snapshot_id: string;
  strategy_startup_candles: number;
  timeframe_items: string[];
  timerange: string;
  trading_mode: string;
};

type PairlistForm = {
  bot_id?: string;
  pairs?: string;
};

const snapshotColumns: ColumnsType<DataSnapshot> = [
  { title: "ID", dataIndex: "id", render: renderCode },
  { title: "交易所", dataIndex: "exchange" },
  { title: "模式", dataIndex: "trading_mode" },
  { title: "周期", dataIndex: "timeframes", render: renderList },
  { title: "K 线类型", dataIndex: "candle_types", render: renderList },
  { title: "区间", dataIndex: "timerange" },
  { title: "状态", dataIndex: "status", render: (value: string) => <Tag color={value === "ready" ? "green" : "gold"}>{value}</Tag> },
];

const defaultSnapshotValues: CreateSnapshotForm = {
  candle_types: ["spot"],
  datadir_ref: "binance/spot",
  exchange: "binance",
  pairlist_snapshot_id: "",
  strategy_startup_candles: 30,
  timeframe_items: ["5m"],
  timerange: "",
  trading_mode: "spot",
};

export function DataCenterPage() {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const snapshotsQuery = useQuery({
    queryKey: ["data-snapshots"],
    queryFn: hubApi.listDataSnapshots,
  });
  const createMutation = useMutation({
    mutationFn: (values: CreateSnapshotForm) => hubApi.createDataSnapshot(toSnapshotPayload(values)),
    onSuccess: async () => {
      setDrawerOpen(false);
      await queryClient.invalidateQueries({ queryKey: ["data-snapshots"] });
    },
  });

  if (snapshotsQuery.error) {
    return <ErrorState error={snapshotsQuery.error} onRetry={() => void snapshotsQuery.refetch()} />;
  }

  return (
    <section className="data-center-page" data-testid="data-center-page">
      <Space className="page-heading" orientation="vertical" size={4}>
        <Typography.Title level={2}>数据中心</Typography.Title>
        <Typography.Text type="secondary">管理数据快照、交易对冻结结果与启动清单引用</Typography.Text>
      </Space>
      <Tabs
        items={[
          {
            key: "snapshots",
            label: "数据快照",
            children: (
              <SnapshotsTab
                loading={snapshotsQuery.isLoading}
                snapshots={snapshotsQuery.data ?? []}
                onCreate={() => setDrawerOpen(true)}
                onOpen={(id) => navigate(`/data/snapshots/${id}`)}
              />
            ),
          },
          { key: "pairlists", label: "Pairlist 解析", children: <PairlistResolveTab /> },
        ]}
      />
      <CreateSnapshotDrawer
        error={createMutation.error}
        open={drawerOpen}
        saving={createMutation.isPending}
        onClose={() => setDrawerOpen(false)}
        onSubmit={(values) => createMutation.mutate(values)}
      />
    </section>
  );
}

function SnapshotsTab({
  loading,
  onCreate,
  onOpen,
  snapshots,
}: {
  loading: boolean;
  snapshots: DataSnapshot[];
  onCreate: () => void;
  onOpen: (id: string) => void;
}) {
  return (
    <Card extra={<Button data-testid="data-snapshot-create" type="primary" onClick={onCreate}>创建快照</Button>}>
      <Table<DataSnapshot>
        columns={snapshotColumns}
        dataSource={snapshots}
        loading={loading}
        pagination={false}
        rowKey="id"
        onRow={(snapshot) =>
          ({
            "data-testid": `data-snapshot-row-${snapshot.id}`,
            onClick: () => onOpen(snapshot.id),
          }) as HTMLAttributes<HTMLElement>
        }
      />
    </Card>
  );
}

function CreateSnapshotDrawer({
  error,
  onClose,
  onSubmit,
  open,
  saving,
}: {
  error: unknown;
  open: boolean;
  saving: boolean;
  onClose: () => void;
  onSubmit: (values: CreateSnapshotForm) => void;
}) {
  return (
    <Drawer destroyOnClose open={open} size="large" title="创建数据快照" onClose={onClose}>
      {error ? <Alert showIcon title="DATA_SNAPSHOT_CREATE_FAILED" type="error" /> : null}
      <Form initialValues={defaultSnapshotValues} layout="vertical" onFinish={onSubmit}>
        <Form.Item label="Exchange" name="exchange" rules={[{ required: true }]}>
          <Input />
        </Form.Item>
        <Form.Item label="Trading Mode" name="trading_mode" rules={[{ required: true }]}>
          <Select options={[{ label: "spot", value: "spot" }, { label: "futures", value: "futures" }]} />
        </Form.Item>
        <Form.Item label="Candle Types" name="candle_types" rules={[{ required: true }]}>
          <Select mode="tags" options={[{ label: "spot", value: "spot" }, { label: "mark", value: "mark" }]} />
        </Form.Item>
        <Form.Item label="Timeframes" name="timeframe_items" rules={[{ required: true }]}>
          <Select mode="tags" options={[{ label: "5m", value: "5m" }, { label: "15m", value: "15m" }, { label: "1h", value: "1h" }]} />
        </Form.Item>
        <Form.Item label="Timerange" name="timerange" rules={[{ required: true }]}>
          <Input placeholder="20240101-20240401" />
        </Form.Item>
        <Form.Item label="Datadir Ref" name="datadir_ref" rules={[{ required: true }]}>
          <Input />
        </Form.Item>
        <Form.Item label="Pairlist Snapshot ID" name="pairlist_snapshot_id" rules={[{ required: true }]}>
          <Input />
        </Form.Item>
        <Form.Item label="Strategy Startup Candles" name="strategy_startup_candles" rules={[{ required: true }]}>
          <InputNumber min={0} />
        </Form.Item>
        <Button htmlType="submit" loading={saving} type="primary">提交快照</Button>
      </Form>
    </Drawer>
  );
}

function PairlistResolveTab() {
  const [result, setResult] = useState<PairlistSnapshot | undefined>();
  const [formError, setFormError] = useState<string | undefined>();
  const mutation = useMutation({
    mutationFn: (values: PairlistForm) => hubApi.resolvePairlist(toPairlistPayload(values)),
    onSuccess: (snapshot) => {
      setFormError(undefined);
      setResult(snapshot);
    },
  });

  function submit(values: PairlistForm) {
    try {
      mutation.mutate(toPairlistForm(values));
    } catch (error) {
      setFormError(error instanceof Error ? error.message : "PAIRLIST_INPUT_INVALID");
    }
  }

  return (
    <Card>
      {formError ? <Alert showIcon title={formError} type="warning" /> : null}
      {mutation.error ? <Alert showIcon title="PAIRLIST_RESOLVE_FAILED" type="error" /> : null}
      <Form layout="vertical" onFinish={submit}>
        <Form.Item label="Bot ID" name="bot_id">
          <Input />
        </Form.Item>
        <Form.Item label="Pairs" name="pairs">
          <Input.TextArea rows={6} />
        </Form.Item>
        <Button data-testid="pairlist-resolve-submit" htmlType="submit" loading={mutation.isPending} type="primary">
          解析 Pairlist
        </Button>
      </Form>
      {result ? <PairlistResult snapshot={result} /> : null}
    </Card>
  );
}

function PairlistResult({ snapshot }: { snapshot: PairlistSnapshot }) {
  return (
    <Descriptions
      className="data-pairlist-result"
      column={1}
      items={[
        { key: "id", label: "ID", children: snapshot.id },
        { key: "source", label: "Source Type", children: snapshot.source_type },
        { key: "count", label: "Pair Count", children: snapshot.pair_count },
      ]}
    />
  );
}

function toSnapshotPayload(values: CreateSnapshotForm) {
  return {
    candle_types: values.candle_types,
    datadir_ref: values.datadir_ref,
    exchange: values.exchange,
    pairlist_snapshot_id: values.pairlist_snapshot_id,
    strategy_startup_candles: values.strategy_startup_candles,
    timeframes: values.timeframe_items,
    timerange: values.timerange,
    trading_mode: values.trading_mode,
  };
}

function toPairlistForm(values: PairlistForm): PairlistForm {
  const pairs = parsePairs(values.pairs);
  const botId = values.bot_id?.trim();

  if (pairs.length === 0 && !botId) {
    throw new Error("Pairs 或 Bot ID 必填");
  }

  return { bot_id: botId, pairs: pairs.join("\n") };
}

function toPairlistPayload(values: PairlistForm) {
  const pairs = parsePairs(values.pairs);

  if (pairs.length > 0) {
    return { pairs };
  }

  return { bot_id: values.bot_id?.trim() };
}

function parsePairs(raw?: string) {
  return (raw ?? "")
    .split(/[\n,]/)
    .map((item) => item.trim())
    .filter(Boolean);
}

function renderCode(value: string) {
  return <Typography.Text code>{value}</Typography.Text>;
}

function renderList(values?: string[]) {
  return (
    <Space wrap>
      {(values ?? []).map((value) => (
        <Tag key={value}>{value}</Tag>
      ))}
    </Space>
  );
}
