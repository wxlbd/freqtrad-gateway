import "@testing-library/jest-dom/vitest";

import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { stubBrowserLayout } from "../../test/matchMedia";
import { useAuth } from "../auth/authStore";
import { SettingsPage } from "./SettingsPage";

describe("SettingsPage", () => {
  beforeEach(() => {
    sessionStorage.clear();
    useAuth.getState().logout();
    stubBrowserLayout(vi);
  });

  it("SettingsPage_ShowsUserRoleAndCapabilityMatrix", () => {
    useAuth.setState({
      accessToken: "a1",
      refreshToken: "r1",
      user: { id: "u1", username: "alice", role: "admin" },
    });

    render(<SettingsPage />);

    expect(screen.getByTestId("settings-page")).toBeInTheDocument();
    expect(screen.getByText("alice")).toBeInTheDocument();
    expect(screen.getByText("admin")).toBeInTheDocument();

    const table = screen.getByRole("table", { name: "能力矩阵" });
    expect(within(table).getByText("Bot 管理")).toBeInTheDocument();
    expect(within(table).getByText("/api/hub/v1/bots")).toBeInTheDocument();
    expect(within(table).getByText("FreqAI 条件能力")).toBeInTheDocument();
  });
});
