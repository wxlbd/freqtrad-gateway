import type { ReactNode } from "react";

import { useAuth } from "../../features/auth/authStore";
import type { Role } from "../../lib/api/types";

const rank: Record<Role, number> = { viewer: 1, operator: 2, admin: 3 };

export function canAccess(role: Role | undefined, minRole: Role): boolean {
  return rank[role ?? "viewer"] >= rank[minRole];
}

export function RoleGate({
  children,
  minRole,
}: {
  children: ReactNode;
  minRole: Role;
}) {
  const role = useAuth((state) => state.user?.role ?? "viewer");

  if (!canAccess(role, minRole)) {
    return null;
  }

  return <>{children}</>;
}
