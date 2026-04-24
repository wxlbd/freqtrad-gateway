import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Card, Col, Descriptions, Form, Input, Modal, Progress, Row, Space, Tabs, Tag, Timeline, Typography } from "antd";
import { useState } from "react";
import { useNavigate, useParams } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { BacktestDetail, Bot, QualityGate } from "../../lib/api/types";
import { ErrorState } from "../../shared/errors/ErrorState";
import { useAuth } from "../auth/authStore";

type ValidationResponse = {
  publishability: {
    status: string;
    reason: string;
  };
  gates: QualityGate[];
};

export function BacktestDetailPage() {
  const { taskId = "" } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const user = useAuth((state) => state.user);
  const [liveOpen, setLiveOpen] = useState(false);
  const [liveError, setLiveError] = useState<string | undefined>();
  const detailQuery = useQuery({
    queryKey: ["backtest", taskId],
    queryFn: () => hubApi.getBacktest(taskId),
    enabled: Boolean(taskId),
  });
  const validationsQuery = useQuery({
    queryKey: ["backtest", taskId, "validations"],
    queryFn: () => hubApi.getValidations(taskId) as Promise<ValidationResponse>,
    enabled: Boolean(taskId),
  });
  const botsQuery = useQuery({ queryKey: ["bots", "publish-targets"], queryFn: hubApi.listBots });
  const actions = usePublishActions(taskId, botsQuery.data ?? [], navigate);

  if (detailQuery.error || validationsQuery.error) {
    return <ErrorState error={detailQuery.error ?? validationsQuery.error} />;
  }

  return (
    <section className="backtest-detail-page">
      <BacktestHeader detail={detailQuery.data} />
      <PublishabilityCard validation={validationsQuery.data} />
      <Tabs
        items={[
          { key: "summary", label: "复盘", children: <SummaryTab detail={detailQuery.data} /> },
          { key: "gates", label: "发布闸门", children: <GatesTab gates={validationsQuery.data?.gates ?? []} isAdmin={user?.role === "admin"} taskId={taskId} queryClient={queryClient} /> },
          { key: "events", label: "事件", children: <EventsTab detail={detailQuery.data} /> },
        ]}
      />
      <PublishActions
        canPublish={validationsQuery.data?.publishability.status === "publishable"}
        dryRunTarget={actions.dryRunTarget}
        isAdmin={user?.role === "admin"}
        liveTarget={actions.liveTarget}
        publishingDryRun={actions.publishDryRun.isPending}
        onDryRun={() => actions.publishDryRun.mutate()}
        onLive={() => setLiveOpen(true)}
      />
      <LivePublishModal
        error={liveError}
        open={liveOpen}
        publishing={actions.publishLive.isPending}
        onCancel={() => {
          setLiveOpen(false);
          setLiveError(undefined);
        }}
        onSubmit={(confirmPhrase) => {
          if (confirmPhrase !== "PUBLISH LIVE") {
            setLiveError("请输入 PUBLISH LIVE");
            return;
          }
          setLiveError(undefined);
          actions.publishLive.mutate(confirmPhrase);
        }}
      />
    </section>
  );
}

function usePublishActions(taskId: string, bots: Bot[], navigate: (path: string) => void) {
  const dryRunTarget = bots.find((bot) => bot.mode === "trade_dry");
  const liveTarget = bots.find((bot) => bot.mode === "trade_live");
  const publishDryRun = useMutation({
    mutationFn: () => hubApi.publishDryRun(taskId, requireTargetID(dryRunTarget)),
    onSuccess: (response) => navigate(`/deployments/${response.deployment_id}`),
  });
  const publishLive = useMutation({
    mutationFn: (confirmPhrase: string) => hubApi.publishLive(taskId, requireTargetID(liveTarget), confirmPhrase),
    onSuccess: (response) => navigate(`/deployments/${response.deployment_id}`),
  });

  return { dryRunTarget, liveTarget, publishDryRun, publishLive };
}

function BacktestHeader({ detail }: { detail?: BacktestDetail }) {
  return (
    <Card loading={!detail} title="回测任务">
      <Descriptions
        column={{ xs: 1, md: 2 }}
        items={[
          { key: "task", label: "Task", children: detail?.task_id ?? "-" },
          { key: "status", label: "状态", children: <Tag>{detail?.status ?? "-"}</Tag> },
          { key: "manifest", label: "Launch Manifest", children: detail?.launch_manifest_id ?? "-" },
          { key: "data", label: "Data Snapshot", children: detail?.data_snapshot_id ?? "-" },
          { key: "strategy", label: "Strategy Ref", children: detail?.strategy_ref ?? "-" },
        ]}
      />
    </Card>
  );
}

function PublishabilityCard({ validation }: { validation?: ValidationResponse }) {
  const publishability = validation?.publishability;

  return (
    <Card className="backtest-section-card" title="Publishability">
      <Row gutter={[16, 16]}>
        <Col xs={24} md={8}>
          <Typography.Title data-testid="publishability-status" level={3}>
            {publishability?.status ?? "loading"}
          </Typography.Title>
        </Col>
        <Col xs={24} md={16}>
          <Typography.Text data-testid="publishability-reason" type="secondary">
            {publishability?.reason ?? ""}
          </Typography.Text>
        </Col>
      </Row>
    </Card>
  );
}

function SummaryTab({ detail }: { detail?: BacktestDetail }) {
  return (
    <Card>
      <Descriptions
        column={1}
        items={[
          { key: "type", label: "Task Type", children: detail?.task_type ?? "-" },
          { key: "artifact", label: "Artifact Prefix", children: detail?.result?.artifact_prefix ?? "-" },
          { key: "metrics", label: "Metrics", children: <JsonBlock value={detail?.result?.metrics} /> },
        ]}
      />
    </Card>
  );
}

function GatesTab({
  gates,
  isAdmin,
  queryClient,
  taskId,
}: {
  gates: QualityGate[];
  isAdmin: boolean;
  taskId: string;
  queryClient: ReturnType<typeof useQueryClient>;
}) {
  return (
    <Row gutter={[16, 16]}>
      {gates.map((gate) => (
        <Col key={gate.gate_type} xs={24} md={12}>
          <GateCard gate={gate} isAdmin={isAdmin} queryClient={queryClient} taskId={taskId} />
        </Col>
      ))}
    </Row>
  );
}

function GateCard({
  gate,
  isAdmin,
  queryClient,
  taskId,
}: {
  gate: QualityGate;
  isAdmin: boolean;
  taskId: string;
  queryClient: ReturnType<typeof useQueryClient>;
}) {
  const override = useMutation({
    mutationFn: () => hubApi.overrideGate(taskId, gate.id ?? gate.gate_type, "manual override"),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["backtest", taskId, "validations"] });
    },
  });

  return (
    <Card title={gate.gate_type}>
      <Typography.Title data-testid={`gate-${gate.gate_type}-status`} level={4}>
        {gate.status}
      </Typography.Title>
      {typeof gate.coverage_pct === "number" ? <Progress percent={gate.coverage_pct} /> : null}
      {isAdmin ? (
        <Button
          data-testid={`gate-override-${gate.gate_type}`}
          loading={override.isPending}
          onClick={() => override.mutate()}
        >
          Override
        </Button>
      ) : null}
    </Card>
  );
}

function EventsTab({ detail }: { detail?: BacktestDetail }) {
  const items = (detail?.events ?? []).map((event) => ({
    content: (
      <Space orientation="vertical" size={2}>
        <Typography.Text strong>{event.phase}</Typography.Text>
        {typeof event.progress_pct === "number" ? <Progress percent={event.progress_pct} size="small" /> : null}
        <Typography.Text type="secondary">{event.message ?? ""}</Typography.Text>
      </Space>
    ),
  }));

  return <Card>{items.length > 0 ? <Timeline items={items} /> : <Typography.Text type="secondary">暂无事件</Typography.Text>}</Card>;
}

function PublishActions({
  canPublish,
  dryRunTarget,
  isAdmin,
  liveTarget,
  onDryRun,
  onLive,
  publishingDryRun,
}: {
  canPublish: boolean;
  dryRunTarget?: Bot;
  isAdmin: boolean;
  liveTarget?: Bot;
  publishingDryRun: boolean;
  onDryRun: () => void;
  onLive: () => void;
}) {
  return (
    <Card className="backtest-section-card">
      <Space>
        <Button
          data-testid="publish-dry-run"
          disabled={!canPublish || !dryRunTarget}
          loading={publishingDryRun}
          type="primary"
          onClick={onDryRun}
        >
          Publish Dry-Run
        </Button>
        {isAdmin ? (
          <Button data-testid="publish-live" disabled={!canPublish || !liveTarget} danger onClick={onLive}>
            Publish Live
          </Button>
        ) : null}
      </Space>
    </Card>
  );
}

function LivePublishModal({
  error,
  onCancel,
  onSubmit,
  open,
  publishing,
}: {
  error?: string;
  open: boolean;
  publishing: boolean;
  onCancel: () => void;
  onSubmit: (confirmPhrase: string) => void;
}) {
  const [form] = Form.useForm<{ confirm_phrase: string }>();

  return (
    <Modal
      destroyOnHidden
      footer={null}
      open={open}
      title="Live 发布确认"
      onCancel={onCancel}
    >
      {error ? <Alert showIcon title={error} type="error" /> : null}
      <Form form={form} layout="vertical" onFinish={(values) => onSubmit(values.confirm_phrase)}>
        <Form.Item label="确认词" name="confirm_phrase" rules={[{ required: true }]}>
          <Input />
        </Form.Item>
        <Button htmlType="submit" loading={publishing} type="primary">
          确认发布
        </Button>
      </Form>
    </Modal>
  );
}

function JsonBlock({ value }: { value?: Record<string, unknown> }) {
  return <pre className="backtest-json-block">{JSON.stringify(value ?? {}, null, 2)}</pre>;
}

function requireTargetID(bot?: Bot) {
  if (!bot?.id) {
    throw new Error("publish target bot is required");
  }

  return bot.id;
}
