import { useQuery } from "@tanstack/react-query";
import { Card, Descriptions, Typography } from "antd";
import { useParams } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { LaunchManifest } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";

export function LaunchManifestDetailPage() {
  const { id = "" } = useParams();
  const query = useQuery({
    queryKey: ["launch-manifest", id],
    queryFn: () => hubApi.getLaunchManifest(id),
    enabled: Boolean(id),
  });

  if (query.error) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  return (
    <Card loading={query.isLoading} title="启动清单详情">
      <ManifestDescriptions manifest={query.data} />
    </Card>
  );
}

function ManifestDescriptions({ manifest }: { manifest?: LaunchManifest }) {
  return (
    <Descriptions
      column={1}
      items={[
        { key: "id", label: "ID", children: <Value testId="launch-manifest-id" value={manifest?.id} /> },
        {
          key: "config",
          label: "Config Ref",
          children: <CodeValue testId="launch-manifest-config-ref" value={manifest?.config_ref} />,
        },
        { key: "data", label: "Data Snapshot", children: manifest?.data_snapshot_id ?? "-" },
        { key: "pairlist", label: "Pairlist Snapshot", children: manifest?.pairlist_snapshot_id ?? "-" },
        { key: "image", label: "Image Digest", children: manifest?.image_digest ?? "-" },
        {
          key: "version",
          label: "Target Version",
          children: <Value testId="launch-manifest-target-version" value={manifest?.target_freqtrade_version} />,
        },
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
