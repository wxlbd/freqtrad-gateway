import { Tag } from "antd";

const greenStatuses = new Set(["online", "running", "completed", "publishable"]);
const goldStatuses = new Set(["degraded", "queued", "not_publishable"]);
const redStatuses = new Set(["offline", "failed", "auth_expired"]);

export function StatusTag({ status }: { status: string }) {
  return <Tag color={statusColor(status)}>{status}</Tag>;
}

function statusColor(status: string): string | undefined {
  if (greenStatuses.has(status)) {
    return "green";
  }

  if (goldStatuses.has(status)) {
    return "gold";
  }

  if (redStatuses.has(status)) {
    return "red";
  }

  return undefined;
}
