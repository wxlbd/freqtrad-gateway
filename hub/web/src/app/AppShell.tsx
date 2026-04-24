import {
  BellOutlined,
  CloudServerOutlined,
  DashboardOutlined,
  DatabaseOutlined,
  ExperimentOutlined,
  RobotOutlined,
  SettingOutlined,
} from "@ant-design/icons";
import { QueryClientProvider } from "@tanstack/react-query";
import { App as AntdApp, ConfigProvider, Layout, Menu, Space, Tag, Typography } from "antd";
import { useMemo, useState } from "react";
import { Link, Outlet, useLocation } from "react-router-dom";

import { useAuth } from "../features/auth/authStore";
import { createQueryClient } from "./query-client";
import { antdLocale, overlayConfig, workbenchTheme } from "./theme";

const navigationItems = [
  { key: "/dashboard", icon: <DashboardOutlined />, label: <Link to="/dashboard">概览</Link> },
  { key: "/bots", icon: <RobotOutlined />, label: <Link to="/bots">机器人</Link> },
  { key: "/data", icon: <DatabaseOutlined />, label: <Link to="/data">数据</Link> },
  { key: "/backtests", icon: <ExperimentOutlined />, label: <Link to="/backtests">回测</Link> },
  {
    key: "/deployments",
    icon: <CloudServerOutlined />,
    label: <Link to="/deployments">部署</Link>,
  },
  { key: "/settings", icon: <SettingOutlined />, label: <Link to="/settings">设置</Link> },
];

function topLevelKey(pathname: string) {
  const matchedItem = navigationItems.find((item) => pathname.startsWith(item.key));

  return matchedItem?.key ?? "/dashboard";
}

export function AppShell() {
  const [queryClient] = useState(() => createQueryClient());
  const location = useLocation();
  const user = useAuth((state) => state.user);
  const selectedKeys = useMemo(() => [topLevelKey(location.pathname)], [location.pathname]);

  return (
    <ConfigProvider
      locale={antdLocale}
      theme={workbenchTheme}
      modal={overlayConfig.modal}
      drawer={overlayConfig.drawer}
    >
      <AntdApp>
        <QueryClientProvider client={queryClient}>
          <Layout className="hub-shell" data-testid="app-shell">
            <Layout.Sider width={232} breakpoint="lg" collapsedWidth={72}>
              <Link className="hub-brand" to="/dashboard">
                <Typography.Text strong>Freqtrade Hub</Typography.Text>
              </Link>
              <Menu
                data-testid="main-navigation"
                mode="inline"
                items={navigationItems}
                selectedKeys={selectedKeys}
              />
            </Layout.Sider>
            <Layout>
              <Layout.Header className="hub-header">
                <Space size={16}>
                  <BellOutlined aria-label="通知" />
                  <Tag color="blue">{user?.role ?? "viewer"}</Tag>
                  <Typography.Text strong>{user?.username ?? "未登录"}</Typography.Text>
                </Space>
              </Layout.Header>
              <Layout.Content className="hub-content">
                <Outlet />
              </Layout.Content>
            </Layout>
          </Layout>
        </QueryClientProvider>
      </AntdApp>
    </ConfigProvider>
  );
}
