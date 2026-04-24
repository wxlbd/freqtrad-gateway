import "@testing-library/jest-dom/vitest";

import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { useAuth } from "../../features/auth/authStore";
import { RoleGate } from "./RoleGate";

describe("RoleGate", () => {
  beforeEach(() => {
    sessionStorage.clear();
    useAuth.getState().logout();
  });

  it("RoleGate_HidesAdminActionForOperator", () => {
    useAuth.setState({
      accessToken: "a",
      user: { id: "u1", username: "operator", role: "operator" },
    });

    render(
      <RoleGate minRole="admin">
        <button type="button">live publish</button>
      </RoleGate>,
    );

    expect(screen.queryByText("live publish")).toBeNull();
  });

  it("RoleGate_ShowsOperatorActionForAdmin", () => {
    useAuth.setState({
      accessToken: "a",
      user: { id: "u1", username: "admin", role: "admin" },
    });

    render(
      <RoleGate minRole="operator">
        <button type="button">dry-run publish</button>
      </RoleGate>,
    );

    expect(screen.getByText("dry-run publish")).toBeInTheDocument();
  });
});
