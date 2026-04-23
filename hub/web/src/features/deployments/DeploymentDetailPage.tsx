import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router-dom";

import { apiRequest } from "../../lib/api/client";

type DeploymentDetail = {
  config_ref: string;
  data_snapshot_id: string;
  pairlist_snapshot_id: string;
  image_digest: string;
  target_freqtrade_version: string;
  drift_status: string;
};

export function DeploymentDetailPage() {
  const { id = "" } = useParams();
  const query = useQuery({
    queryKey: ["deployment", id],
    queryFn: () => apiRequest<DeploymentDetail>(`/deployments/${id}`),
  });

  const detail = query.data;

  return (
    <section className="space-y-6">
      {detail?.drift_status === "drift" ? (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-200" role="alert">
          检测到配置漂移
        </div>
      ) : null}

      <div className="grid gap-4 md:grid-cols-2">
        <Field label="Config Ref" testId="deployment-config-ref" value={detail?.config_ref} />
        <Field label="Data Snapshot" testId="deployment-data-snapshot-id" value={detail?.data_snapshot_id} />
        <Field label="Pairlist Snapshot" testId="deployment-pairlist-snapshot-id" value={detail?.pairlist_snapshot_id} />
        <Field label="Image Digest" testId="deployment-image-digest" value={detail?.image_digest} />
        <Field label="Target Version" testId="deployment-target-version" value={detail?.target_freqtrade_version} />
      </div>
    </section>
  );
}

function Field({ label, testId, value }: { label: string; testId: string; value?: string }) {
  return (
    <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-5">
      <div className="text-xs uppercase tracking-[0.24em] text-zinc-500">{label}</div>
      <div className="mt-3 text-sm text-zinc-100" data-testid={testId}>
        {value ?? "-"}
      </div>
    </div>
  );
}
