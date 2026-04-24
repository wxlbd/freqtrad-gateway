import { useQuery } from "@tanstack/react-query";
import { Card, Descriptions, Space, Tag } from "antd";
import { useParams } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { PairlistSnapshot } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";

type PairlistDetail = PairlistSnapshot & {
  pairs?: string[];
};

export function PairlistDetailPage() {
  const { id = "" } = useParams();
  const query = useQuery({
    queryKey: ["pairlist", id],
    queryFn: () => hubApi.getPairlist(id) as Promise<PairlistDetail>,
    enabled: Boolean(id),
  });

  if (query.error) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  return (
    <Card loading={query.isLoading} title="交易对列表详情">
      <PairlistDescriptions pairlist={query.data} />
      <PairList pairs={query.data?.pairs ?? []} />
    </Card>
  );
}

function PairlistDescriptions({ pairlist }: { pairlist?: PairlistDetail }) {
  return (
    <Descriptions
      column={1}
      items={[
        { key: "id", label: "ID", children: <Value testId="pairlist-id" value={pairlist?.id} /> },
        {
          key: "source",
          label: "来源",
          children: <Value testId="pairlist-source-type" value={pairlist?.source_type} />,
        },
        {
          key: "count",
          label: "数量",
          children: <span data-testid="pairlist-pair-count">{pairlist?.pair_count ?? "-"}</span>,
        },
        { key: "ref", label: "对象引用", children: pairlist?.pairlist_ref ?? "-" },
      ]}
    />
  );
}

function PairList({ pairs }: { pairs: string[] }) {
  if (pairs.length === 0) {
    return null;
  }

  return (
    <Space wrap>
      {pairs.map((pair) => (
        <Tag key={pair}>{pair}</Tag>
      ))}
    </Space>
  );
}

function Value({ testId, value }: { testId: string; value?: string }) {
  return <span data-testid={testId}>{value ?? "-"}</span>;
}
