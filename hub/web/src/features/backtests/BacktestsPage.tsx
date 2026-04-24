import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Card, Drawer, Empty, Form, Input, Space, Steps, Table, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { HTMLAttributes } from "react";
import { useState } from "react";
import { useNavigate } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { BacktestRow } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";

type CreateBacktestForm = {
  data_snapshot_id: string;
  launch_manifest_id: string;
  strategy_ref: string;
};

const columns: ColumnsType<BacktestRow> = [
  { title: "Task", dataIndex: "task_id", render: renderCode },
  { title: "Strategy", dataIndex: "strategy" },
  {
    title: "Status",
    dataIndex: "status",
    render: (status: string, row) => <Tag data-testid={`backtest-status-${row.task_id}`}>{status}</Tag>,
  },
  {
    title: "Publishable",
    dataIndex: "publishable",
    render: (value: boolean) => <Tag color={value ? "green" : "default"}>{value ? "yes" : "no"}</Tag>,
  },
];

export function BacktestsPage() {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: ["backtests"],
    queryFn: hubApi.listBacktests,
  });
  const createMutation = useMutation({
    mutationFn: (values: CreateBacktestForm) => hubApi.createBacktest(values),
    onSuccess: async () => {
      setDrawerOpen(false);
      await queryClient.invalidateQueries({ queryKey: ["backtests"] });
    },
  });

  if (query.error) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  return (
    <section className="backtests-page">
      <PageHeading onCreate={() => setDrawerOpen(true)} />
      <BacktestsTable
        items={query.data ?? []}
        loading={query.isLoading}
        onOpen={(taskId) => navigate(`/backtests/${taskId}`)}
      />
      <CreateBacktestDrawer
        error={createMutation.error}
        open={drawerOpen}
        saving={createMutation.isPending}
        onClose={() => setDrawerOpen(false)}
        onSubmit={(values) => createMutation.mutate(values)}
      />
    </section>
  );
}

function PageHeading({ onCreate }: { onCreate: () => void }) {
  return (
    <Space className="page-heading" orientation="vertical" size={4}>
      <Typography.Title level={2}>回测工作台</Typography.Title>
      <Typography.Text type="secondary">创建、跟踪与发布回测任务</Typography.Text>
      <Button data-testid="backtest-create" type="primary" onClick={onCreate}>
        创建回测
      </Button>
    </Space>
  );
}

function BacktestsTable({
  items,
  loading,
  onOpen,
}: {
  items: BacktestRow[];
  loading: boolean;
  onOpen: (taskId: string) => void;
}) {
  return (
    <Card>
      {items.length === 0 && !loading ? (
        <Empty data-testid="backtest-empty" description="暂无回测任务" />
      ) : (
        <Table<BacktestRow>
          columns={columns}
          dataSource={items}
          loading={loading}
          pagination={false}
          rowKey="task_id"
          onRow={(item) =>
            ({
              "data-testid": `backtest-row-${item.task_id}`,
              onClick: () => onOpen(item.task_id),
            }) as HTMLAttributes<HTMLElement>
          }
        />
      )}
    </Card>
  );
}

function CreateBacktestDrawer({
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
  onSubmit: (values: CreateBacktestForm) => void;
}) {
  return (
    <Drawer destroyOnClose open={open} size="large" title="创建回测" onClose={onClose}>
      {error ? <Alert showIcon title="BACKTEST_CREATE_FAILED" type="error" /> : null}
      <Steps
        current={0}
        items={[
          { title: "选择清单" },
          { title: "确认数据" },
          { title: "提交任务" },
        ]}
      />
      <Form className="backtest-create-form" layout="vertical" onFinish={onSubmit}>
        <Form.Item label="Launch Manifest ID" name="launch_manifest_id" rules={[{ required: true }]}>
          <Input />
        </Form.Item>
        <Form.Item label="Data Snapshot ID" name="data_snapshot_id" rules={[{ required: true }]}>
          <Input />
        </Form.Item>
        <Form.Item label="Strategy Ref" name="strategy_ref" rules={[{ required: true }]}>
          <Input />
        </Form.Item>
        <Button htmlType="submit" loading={saving} type="primary">
          提交回测
        </Button>
      </Form>
    </Drawer>
  );
}

function renderCode(value: string) {
  return <Typography.Text code>{value}</Typography.Text>;
}
