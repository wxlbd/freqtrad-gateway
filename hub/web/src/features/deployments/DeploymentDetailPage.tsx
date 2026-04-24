import { useQuery } from "@tanstack/react-query";
import { Alert, Card, Descriptions, Space, Tag, Typography } from "antd";
import { useParams } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { DeploymentDetail } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";

export function DeploymentDetailPage() {
  const { id = "" } = useParams();
  const query = useQuery({
    queryKey: ["deployment", id],
    queryFn: () => hubApi.getDeployment(id),
    enabled: Boolean(id),
  });

  if (query.error) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  return (
    <section className="deployment-detail-page">
      <Space className="page-heading" orientation="vertical" size={4}>
        <Typography.Title level={2}>部署详情</Typography.Title>
        <Typography.Text type="secondary">核对发布目标、启动清单与运行漂移状态</Typography.Text>
      </Space>
      {query.data?.drift_status === "drift" ? (
        <Alert showIcon role="alert" type="warning" title="检测到配置漂移" />
      ) : null}
      <Card loading={query.isLoading} title="发布追溯">
        <DeploymentDescriptions deployment={query.data} />
      </Card>
    </section>
  );
}

function DeploymentDescriptions({ deployment }: { deployment?: DeploymentDetail }) {
  return (
    <Descriptions
      column={1}
      items={[
        { key: "deployment", label: "Deployment", children: deployment?.deployment_id ?? "-" },
        { key: "manifest", label: "Launch Manifest", children: deployment?.launch_manifest_id ?? "-" },
        { key: "target", label: "Target Bot", children: deployment?.target_bot ?? deployment?.target_bot_id ?? "-" },
        {
          key: "drift",
          label: "Drift",
          children: <Tag color={deployment?.drift_status === "drift" ? "red" : "green"}>{deployment?.drift_status ?? "-"}</Tag>,
        },
        { key: "config", label: "Config Ref", children: <CodeValue testId="deployment-config-ref" value={deployment?.config_ref} /> },
        { key: "data", label: "Data Snapshot", children: <Value testId="deployment-data-snapshot-id" value={deployment?.data_snapshot_id} /> },
        { key: "pairlist", label: "Pairlist Snapshot", children: <Value testId="deployment-pairlist-snapshot-id" value={deployment?.pairlist_snapshot_id} /> },
        { key: "image", label: "Image Digest", children: <CodeValue testId="deployment-image-digest" value={deployment?.image_digest} /> },
        { key: "version", label: "Target Version", children: <Value testId="deployment-target-version" value={deployment?.target_freqtrade_version} /> },
      ]}
    />
  );
}

function CodeValue({ testId, value }: { testId: string; value?: string }) {
  return (
    <Typography.Text code data-testid={testId}>
      {value ?? "-"}
    </Typography.Text>
  );
}

function Value({ testId, value }: { testId: string; value?: string }) {
  return <span data-testid={testId}>{value ?? "-"}</span>;
}
