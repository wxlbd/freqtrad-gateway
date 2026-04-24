import { useEffect, useMemo, useState } from "react";

import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Card, Col, Descriptions, Form, Input, Row, Select, Table, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { HTMLAttributes } from "react";
import { useParams } from "react-router-dom";

import { ApiError } from "../../lib/api/client";
import { hubApi } from "../../lib/api/resources";
import { useBotWorkspace } from "../bots/BotDetailPage";

type DiffEntry = {
  path: string;
  before: string;
  after: string;
};

const allowedFields = [
  "timeframe",
  "minimal_roi",
  "stoploss",
  "use_exit_signal",
  "exit_profit_only",
  "ignore_roi_if_entry_signal",
  "unfilledtimeout",
  "max_open_trades",
  "order_types",
  "order_time_in_force",
  "pairlists",
  "exchange.pair_whitelist",
  "exchange.pair_blacklist",
];

const blockedFields = ["informative_pairs", "populate_entry_trend", "freqai.enabled"];

const fieldDraftDefaults: Record<string, unknown> = {
  timeframe: "5m",
  minimal_roi: { "0": 0.01 },
  stoploss: -0.1,
  use_exit_signal: true,
  exit_profit_only: false,
  ignore_roi_if_entry_signal: false,
  unfilledtimeout: { entry: 10, exit: 10, unit: "minutes" },
  max_open_trades: 1,
  order_types: { entry: "limit", exit: "limit" },
  order_time_in_force: { entry: "gtc", exit: "gtc" },
  pairlists: [{ method: "StaticPairList" }],
  "exchange.pair_whitelist": ["BTC/USDT"],
  "exchange.pair_blacklist": [],
};

export function RuntimeConfigPage() {
  const { id = "" } = useParams();
  const queryClient = useQueryClient();
  const { bot, runtimeConfig } = useBotWorkspace();
  const [field, setField] = useState("timeframe");
  const [rawJson, setRawJson] = useState(() => buildDraftValue(undefined, "timeframe"));
  const [diff, setDiff] = useState<DiffEntry[]>([]);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const isJsonValid = useMemo(() => isValidJson(rawJson), [rawJson]);

  useEffect(() => {
    setRawJson(buildDraftValue(runtimeConfig, field));
  }, [field, runtimeConfig]);

  async function handleSubmit() {
    setFieldErrors({});
    setSaving(true);

    try {
      const response = await hubApi.updateRuntimeConfig(id, {
        patches: [{ path: field, value: JSON.parse(rawJson) }],
      });
      await hubApi.reloadRuntimeConfig(id);
      await queryClient.invalidateQueries({ queryKey: ["bot", id, "config"] });
      setDiff(response.diff);
    } catch (error) {
      setFieldErrors(resolveFieldErrors(error));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="runtime-config-page">
      <Row gutter={[16, 16]}>
        <Col xs={24} xl={16}>
          <EditorCard
            field={field}
            fieldErrors={fieldErrors}
            isJsonValid={isJsonValid}
            rawJson={rawJson}
            saving={saving}
            onFieldChange={setField}
            onJsonChange={setRawJson}
            onSubmit={handleSubmit}
          />
        </Col>
        <Col xs={24} xl={8}>
          <SnapshotCard botName={bot?.name ?? "-"} mode={bot?.mode ?? "-"} runtimeConfig={runtimeConfig} />
          <BlockedFieldsCard />
        </Col>
      </Row>
      <DiffCard diff={diff} />
    </div>
  );
}

function EditorCard({
  field,
  fieldErrors,
  isJsonValid,
  onFieldChange,
  onJsonChange,
  onSubmit,
  rawJson,
  saving,
}: {
  field: string;
  fieldErrors: Record<string, string>;
  isJsonValid: boolean;
  rawJson: string;
  saving: boolean;
  onFieldChange: (field: string) => void;
  onJsonChange: (value: string) => void;
  onSubmit: () => void;
}) {
  return (
    <Card title="运行参数编辑器">
      <Form layout="vertical">
        <Form.Item label="字段">
          <Select
            data-testid="runtime-config-field-select"
            options={fieldOptions}
            value={field}
            virtual={false}
            onChange={onFieldChange}
          />
        </Form.Item>
        <Form.Item label="JSON 值">
          <Input.TextArea
            data-testid="runtime-config-json-input"
            rows={10}
            spellCheck={false}
            value={rawJson}
            onChange={(event) => onJsonChange(event.target.value)}
          />
        </Form.Item>
        {!isJsonValid ? <Alert showIcon title="JSON 格式无效" type="warning" /> : null}
        <FieldErrors errors={fieldErrors} />
        <Button
          data-testid="runtime-config-submit"
          disabled={!isJsonValid}
          loading={saving}
          type="primary"
          onClick={onSubmit}
        >
          提交变更
        </Button>
      </Form>
    </Card>
  );
}

function SnapshotCard({
  botName,
  mode,
  runtimeConfig,
}: {
  botName: string;
  mode: string;
  runtimeConfig?: Record<string, unknown>;
}) {
  return (
    <Card className="runtime-config-side-card" title="当前运行快照">
      <Descriptions
        column={1}
        items={[
          { key: "bot", label: "Bot", children: botName },
          { key: "mode", label: "模式", children: mode },
          { key: "strategy", label: "策略", children: stringValue(runtimeConfig?.strategy) ?? "-" },
          { key: "timeframe", label: "周期", children: stringValue(runtimeConfig?.timeframe) ?? "-" },
          { key: "max", label: "最大开仓", children: formatNumber(runtimeConfig?.max_open_trades) },
        ]}
      />
    </Card>
  );
}

function BlockedFieldsCard() {
  return (
    <Card className="runtime-config-side-card" title="受限字段">
      <Typography.Paragraph type="secondary">这些路径不属于运行参数白名单，不能在此页面直接修改。</Typography.Paragraph>
      {blockedFields.map((item) => (
        <Tag data-testid={`blocked-field-${item}`} key={item}>
          {item}
        </Tag>
      ))}
    </Card>
  );
}

function DiffCard({ diff }: { diff: DiffEntry[] }) {
  return (
    <Card className="runtime-config-diff-card" title="变更预览">
      <Table<DiffEntry>
        columns={diffColumns}
        dataSource={diff}
        locale={{ emptyText: "尚未生成 diff。提交运行参数变更后会在这里展示差异。" }}
        pagination={false}
        rowKey="path"
        onRow={(entry) =>
          ({
            "data-testid": `config-diff-row-${entry.path}`,
          }) as HTMLAttributes<HTMLElement>
        }
      />
    </Card>
  );
}

function FieldErrors({ errors }: { errors: Record<string, string> }) {
  return (
    <>
      {Object.entries(errors).map(([name, message]) => (
        <Alert
          data-testid={`field-error-${name}`}
          key={name}
          role="alert"
          showIcon
          title={message}
          type="error"
        />
      ))}
    </>
  );
}

const fieldOptions = [
  ...allowedFields.map((item) => ({ label: item, value: item })),
  ...blockedFields.map((item) => ({
    disabled: true,
    label: <span data-testid={`blocked-option-${item}`}>{item}</span>,
    value: item,
  })),
];

const diffColumns: ColumnsType<DiffEntry> = [
  { title: "路径", dataIndex: "path" },
  { title: "Before", dataIndex: "before", render: renderCode },
  { title: "After", dataIndex: "after", render: renderCode },
];

function renderCode(value: string) {
  return <Typography.Text code>{value}</Typography.Text>;
}

function buildDraftValue(config: Record<string, unknown> | undefined, field: string) {
  const current = readFieldValue(config, field);
  const value = current ?? fieldDraftDefaults[field] ?? "";
  return JSON.stringify(value, null, 2);
}

function readFieldValue(config: Record<string, unknown> | undefined, path: string) {
  let current: unknown = config;

  for (const segment of path.split(".")) {
    if (!current || typeof current !== "object" || Array.isArray(current)) {
      return undefined;
    }

    current = (current as Record<string, unknown>)[segment];
  }

  return current;
}

function resolveFieldErrors(error: unknown) {
  if (!(error instanceof ApiError)) {
    throw error;
  }

  const details = error.details as { field?: string } | undefined;
  return details?.field ? { [details.field]: `${details.field} 校验失败` } : { _form: error.code };
}

function isValidJson(rawJson: string) {
  try {
    JSON.parse(rawJson);
    return true;
  } catch {
    return false;
  }
}

function formatNumber(value: unknown) {
  return typeof value === "number" ? String(value) : "-";
}

function stringValue(value: unknown) {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}
