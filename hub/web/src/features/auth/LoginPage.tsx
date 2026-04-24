import { LockOutlined, UserOutlined } from "@ant-design/icons";
import { Alert, Button, Card, ConfigProvider, Form, Input, Space, Typography } from "antd";
import { useState } from "react";

import { antdLocale, workbenchTheme } from "../../app/theme";
import { ApiError } from "../../lib/api/client";
import { useAuth } from "./authStore";

type LoginValues = {
  username: string;
  password: string;
};

type LoginFormProps = {
  error?: string;
  loading: boolean;
  onFinish: (values: LoginValues) => Promise<void>;
};

const usernameRules = [{ required: true, message: "请输入用户名" }];
const passwordRules = [{ required: true, message: "请输入密码" }];

function mapErrorCode(code?: string) {
  if (code === "INVALID_CREDENTIALS") {
    return "用户名或密码错误";
  }

  return "登录失败，请稍后重试";
}

function LoginHeader() {
  return (
    <Space orientation="vertical" size={4}>
      <Typography.Title level={2}>Freqtrade Hub</Typography.Title>
      <Typography.Text type="secondary">交易工作台访问认证</Typography.Text>
    </Space>
  );
}

function LoginForm({ error, loading, onFinish }: LoginFormProps) {
  return (
    <Form<LoginValues>
      aria-label="登录表单"
      className="login-form"
      layout="vertical"
      requiredMark={false}
      onFinish={onFinish}
    >
      <Form.Item label="用户名" name="username" rules={usernameRules}>
        <Input autoComplete="username" prefix={<UserOutlined />} size="large" />
      </Form.Item>
      <Form.Item label="密码" name="password" rules={passwordRules}>
        <Input.Password
          autoComplete="current-password"
          prefix={<LockOutlined />}
          size="large"
        />
      </Form.Item>

      {error ? <Alert data-testid="login-error" showIcon title={error} type="error" /> : null}

      <Button
        aria-label="登录"
        block
        htmlType="submit"
        loading={loading}
        size="large"
        type="primary"
      >
        登录
      </Button>
    </Form>
  );
}

export function LoginPage() {
  const login = useAuth((state) => state.login);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string>();

  async function handleFinish(values: LoginValues) {
    setLoading(true);
    setError(undefined);

    try {
      await login(values.username, values.password);
    } catch (cause) {
      setError(cause instanceof ApiError ? mapErrorCode(cause.code) : mapErrorCode());
    } finally {
      setLoading(false);
    }
  }

  return (
    <ConfigProvider locale={antdLocale} theme={workbenchTheme}>
      <main className="login-page" data-testid="login-page">
        <Card className="login-card">
          <LoginHeader />
          <LoginForm error={error} loading={loading} onFinish={handleFinish} />
        </Card>
      </main>
    </ConfigProvider>
  );
}
