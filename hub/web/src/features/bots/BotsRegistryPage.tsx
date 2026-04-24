import { MoreOutlined, PlusOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Card, Dropdown, Space, Table, Typography } from "antd";
import type { MenuProps } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { HTMLAttributes, MouseEvent } from "react";
import { useNavigate } from "react-router-dom";

import { hubApi } from "../../lib/api/resources";
import type { Bot } from "../../lib/api/types";
import { RoleGate } from "../../shared/auth/RoleGate";
import { ErrorState } from "../../shared/errors/ErrorState";
import { StatusTag } from "../../shared/status/StatusTag";

const actionItems: MenuProps["items"] = [
  { key: "start", label: "启动" },
  { key: "stop", label: "停止" },
  { key: "pause", label: "暂停" },
  { key: "reload-config", label: "重载配置" },
];

export function BotsRegistryPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const botsQuery = useQuery({
    queryKey: ["bots"],
    queryFn: hubApi.listBots,
    refetchInterval: 30_000,
  });
  const actionMutation = useMutation({
    mutationFn: ({ action, id }: { action: string; id: string }) =>
      hubApi.botAction(id, action),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["bots"] });
    },
  });

  if (botsQuery.error) {
    return <ErrorState error={botsQuery.error} onRetry={() => void botsQuery.refetch()} />;
  }

  return (
    <div data-testid="bots-registry-page">
      <PageHeading />
      {actionMutation.error ? <Alert showIcon title="BOT_ACTION_FAILED" type="error" /> : null}
      <Card
        extra={
          <RoleGate minRole="operator">
            <Button icon={<PlusOutlined />} type="primary">注册 Bot</Button>
          </RoleGate>
        }
        title="Bot 注册表"
      >
        <Table<Bot>
          columns={createColumns((bot, action) => actionMutation.mutate({ action, id: bot.id }))}
          dataSource={botsQuery.data ?? []}
          loading={botsQuery.isLoading}
          pagination={false}
          rowKey="id"
          onRow={(bot) =>
            ({
              "data-testid": `bot-row-${bot.id}`,
              onClick: () => navigate(`/bots/${bot.id}/overview`),
            }) as HTMLAttributes<HTMLElement>
          }
        />
      </Card>
    </div>
  );
}

function PageHeading() {
  return (
    <Space className="page-heading" orientation="vertical" size={4}>
      <Typography.Title level={2}>机器人注册表</Typography.Title>
      <Typography.Text type="secondary">集中查看和控制已接入的 Freqtrade Bot</Typography.Text>
    </Space>
  );
}

function createColumns(onAction: (bot: Bot, action: string) => void): ColumnsType<Bot> {
  return [
    { title: "名称", dataIndex: "name" },
    { title: "模式", dataIndex: "mode" },
    {
      title: "状态",
      dataIndex: "state",
      render: (value: string) => <StatusTag status={value} />,
    },
    { title: "版本", dataIndex: "version", render: (value?: string) => value ?? "-" },
    {
      title: "操作",
      render: (_, bot) => <BotActions bot={bot} onAction={onAction} />,
    },
  ];
}

function BotActions({
  bot,
  onAction,
}: {
  bot: Bot;
  onAction: (bot: Bot, action: string) => void;
}) {
  function stopPropagation(event: MouseEvent<HTMLElement>) {
    event.stopPropagation();
  }

  return (
    <RoleGate minRole="operator">
      <Dropdown
        menu={{
          items: actionItems,
          onClick: ({ key }) => onAction(bot, String(key)),
        }}
        trigger={["click"]}
      >
        <Button
          aria-label={`${bot.name} 操作`}
          data-testid={`bot-actions-${bot.id}`}
          icon={<MoreOutlined />}
          onClick={stopPropagation}
        />
      </Dropdown>
    </RoleGate>
  );
}
