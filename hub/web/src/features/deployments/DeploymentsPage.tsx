import { useQuery } from "@tanstack/react-query";
import { Card, Empty, Segmented, Space, Table, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { HTMLAttributes } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { DeploymentRow } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";

type DeploymentMode = "dry_run" | "live";

const columns: ColumnsType<DeploymentRow> = [
  { title: "Deployment", dataIndex: "deployment_id", render: renderCode },
  { title: "Bot", render: (_, row) => row.target_bot ?? row.target_bot_id ?? "-" },
  { title: "Manifest", dataIndex: "launch_manifest_id", render: renderCode },
  {
    title: "Drift",
    dataIndex: "drift_status",
    render: (value: string) => <Tag color={driftColor(value)}>{value}</Tag>,
  },
  { title: "Created", dataIndex: "created_at" },
  { title: "By", dataIndex: "created_by" },
];

export function DeploymentsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const mode: DeploymentMode = searchParams.get("mode") === "live" ? "live" : "dry_run";
  const navigate = useNavigate();
  const query = useQuery({
    queryKey: ["deployments", mode],
    queryFn: () => hubApi.listDeployments(mode),
  });

  if (query.error) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  return (
    <section className="deployments-page">
      <Space className="page-heading" orientation="vertical" size={4}>
        <Typography.Title level={2}>部署治理</Typography.Title>
        <Typography.Text type="secondary">审阅 dry-run 与 live 发布记录、漂移状态和启动清单链路</Typography.Text>
      </Space>
      <Card
        extra={
          <Segmented<DeploymentMode>
            aria-label="部署模式"
            options={[
              { label: <span data-testid="deployments-tab-dry-run">dry_run</span>, value: "dry_run" },
              { label: <span data-testid="deployments-tab-live">live</span>, value: "live" },
            ]}
            value={mode}
            onChange={(nextMode) => setSearchParams({ mode: nextMode })}
          />
        }
      >
        <DeploymentsTable
          loading={query.isLoading}
          rows={query.data ?? []}
          onOpen={(deploymentId) => navigate(`/deployments/${deploymentId}`)}
        />
      </Card>
    </section>
  );
}

function DeploymentsTable({
  loading,
  onOpen,
  rows,
}: {
  loading: boolean;
  rows: DeploymentRow[];
  onOpen: (deploymentId: string) => void;
}) {
  if (rows.length === 0 && !loading) {
    return <Empty data-testid="deployments-empty" description="暂无部署记录" />;
  }

  return (
    <Table<DeploymentRow>
      columns={columns}
      dataSource={rows}
      loading={loading}
      pagination={false}
      rowKey="deployment_id"
      onRow={(row) =>
        ({
          "data-testid": `deployment-row-${row.deployment_id}`,
          onClick: () => onOpen(row.deployment_id),
        }) as HTMLAttributes<HTMLElement>
      }
    />
  );
}

function driftColor(status: string) {
  return status === "drift" ? "red" : "green";
}

function renderCode(value: string) {
  return <Typography.Text code>{value}</Typography.Text>;
}
