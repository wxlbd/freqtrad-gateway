import { Alert, Button, Result } from "antd";

import { ApiError } from "../../lib/api/client";

export function ErrorState({
  error,
  onRetry,
}: {
  error: unknown;
  onRetry?: () => void;
}) {
  if (error instanceof ApiError && error.code === "FEATURE_NOT_ENABLED") {
    return (
      <Result
        status="warning"
        title="Feature not enabled"
        subTitle="FEATURE_NOT_ENABLED"
        extra={onRetry ? <Button onClick={onRetry}>Retry</Button> : undefined}
      />
    );
  }

  if (error instanceof ApiError) {
    return (
      <Alert
        type="error"
        showIcon
        title={error.code}
        description={buildApiDescription(error)}
        action={onRetry ? <Button onClick={onRetry}>Retry</Button> : undefined}
      />
    );
  }

  return (
    <Alert
      type="error"
      showIcon
      title="NETWORK_ERROR"
      description="Network request failed"
      action={onRetry ? <Button onClick={onRetry}>Retry</Button> : undefined}
    />
  );
}

function buildApiDescription(error: ApiError): string {
  const parts = [`HTTP ${error.status}`];

  if (error.requestId) {
    parts.push(`Request ${error.requestId}`);
  }

  return parts.join(" / ");
}
