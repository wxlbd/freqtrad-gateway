import { ApiOutlined, SafetyCertificateOutlined, UserOutlined } from "@ant-design/icons";
import { Card, Col, Descriptions, Row, Space, Table, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { ReactNode } from "react";

import { useAuth } from "../auth/authStore";

type CapabilityState = "enabled" | "conditional" | "admin";

type Capability = {
  key: string;
  name: string;
  api: string;
  scope: string;
  state: CapabilityState;
};

const capabilities: Capability[] = [
  {
    key: "bots",
    name: "Bot 管理",
    api: "/api/hub/v1/bots",
    scope: "机器人注册、控制、运行状态",
    state: "enabled",
  },
  {
    key: "data",
    name: "数据中心",
    api: "/api/hub/v1/data-snapshots",
    scope: "数据快照、交易对列表、启动清单",
    state: "enabled",
  },
  {
    key: "backtests",
    name: "回测任务",
    api: "/api/hub/v1/backtests",
    scope: "回测创建、结果、发布闸门",
    state: "enabled",
  },
  {
    key: "deployments",
    name: "部署审计",
    api: "/api/hub/v1/deployments",
    scope: "Dry-run 与 Live 发布记录",
    state: "enabled",
  },
  {
    key: "freqai",
    name: "FreqAI 条件能力",
    api: "/api/hub/v1/bots/:id/freqai/*",
    scope: "仅在 Bot 启用 FreqAI 时可用",
    state: "conditional",
  },
  {
    key: "quality-gate",
    name: "质量闸门覆盖",
    api: "/api/hub/v1/backtests/:id/validations/:gate/override",
    scope: "仅管理员可覆盖发布闸门",
    state: "admin",
  },
];

const stateColor: Record<CapabilityState, string> = {
  enabled: "green",
  conditional: "gold",
  admin: "blue",
};

const stateLabel: Record<CapabilityState, string> = {
  enabled: "已启用",
  conditional: "条件启用",
  admin: "管理员",
};

const capabilityColumns: ColumnsType<Capability> = [
  {
    title: "能力",
    dataIndex: "name",
    render: (value: string) => <Typography.Text strong>{value}</Typography.Text>,
  },
  {
    title: "范围",
    dataIndex: "scope",
  },
  {
    title: "API",
    dataIndex: "api",
    render: (value: string) => <Typography.Text code>{value}</Typography.Text>,
  },
  {
    title: "状态",
    dataIndex: "state",
    render: (value: CapabilityState) => (
      <Tag color={stateColor[value]}>{stateLabel[value]}</Tag>
    ),
  },
];

function CardTitle({ icon, label }: { icon: ReactNode; label: string }) {
  return (
    <Space>
      {icon}
      {label}
    </Space>
  );
}

function PageHeading() {
  return (
    <Space className="page-heading" orientation="vertical" size={4}>
      <Typography.Title level={2}>系统设置</Typography.Title>
      <Typography.Text type="secondary">账号上下文与 Hub API 能力边界</Typography.Text>
    </Space>
  );
}

function UserCard({ role, username }: { role: string; username: string }) {
  return (
    <Card title={<CardTitle icon={<UserOutlined />} label="当前用户" />}>
      <Descriptions
        column={1}
        items={[
          { key: "username", label: "用户名", children: username },
          {
            key: "role",
            label: "角色",
            children: <Tag color={role === "admin" ? "blue" : "default"}>{role}</Tag>,
          },
        ]}
      />
    </Card>
  );
}

function SessionPolicyCard() {
  return (
    <Card title={<CardTitle icon={<SafetyCertificateOutlined />} label="会话策略" />}>
      <Descriptions
        column={1}
        items={[
          { key: "access", label: "访问令牌", children: "仅保存在浏览器会话存储" },
          { key: "bot-token", label: "Bot Token", children: "前端不持久化" },
          { key: "rbac", label: "权限模型", children: "admin / operator / viewer" },
        ]}
      />
    </Card>
  );
}

function CapabilityMatrix() {
  return (
    <Card
      className="settings-capability-card"
      title={<CardTitle icon={<ApiOutlined />} label="能力矩阵" />}
    >
      <Table<Capability>
        aria-label="能力矩阵"
        columns={capabilityColumns}
        dataSource={capabilities}
        pagination={false}
        rowKey="key"
        size="middle"
      />
    </Card>
  );
}

export function SettingsPage() {
  const user = useAuth((state) => state.user);
  const role = user?.role ?? "viewer";

  return (
    <div className="settings-page" data-testid="settings-page">
      <PageHeading />

      <Row gutter={[16, 16]}>
        <Col xs={24} lg={10}>
          <UserCard role={role} username={user?.username ?? "-"} />
        </Col>
        <Col xs={24} lg={14}>
          <SessionPolicyCard />
        </Col>
      </Row>

      <CapabilityMatrix />
    </div>
  );
}
