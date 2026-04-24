import "@testing-library/jest-dom/vitest";

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { configureApiClient } from "../../lib/api/client";
import { stubBrowserLayout } from "../../test/matchMedia";
import { LoginPage } from "./LoginPage";
import { useAuth } from "./authStore";

describe("LoginPage", () => {
  beforeEach(() => {
    sessionStorage.clear();
    useAuth.getState().logout();
    configureApiClient({});
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
  });

  it("LoginPage_SubmitsAndPersistsToken", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            data: {
              access_token: "a1",
              refresh_token: "r1",
              user: { id: "u1", username: "alice", role: "admin" },
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      ),
    );

    render(<LoginPage />);

    fireEvent.change(screen.getByLabelText("用户名"), {
      target: { value: "alice" },
    });
    fireEvent.change(screen.getByLabelText("密码"), {
      target: { value: "secret" },
    });
    fireEvent.click(screen.getByRole("button", { name: "登录" }));

    await waitFor(() => {
      const persisted = sessionStorage.getItem("hub-auth");
      expect(persisted).not.toBeNull();
      expect(useAuth.getState().accessToken).toBe("a1");
      expect(useAuth.getState().user?.username).toBe("alice");
    });
  });

  it("LoginPage_RendersAntDesignForm", () => {
    render(<LoginPage />);

    expect(screen.getByTestId("login-page")).toBeInTheDocument();
    expect(screen.getByRole("form", { name: "登录表单" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "登录" })).toHaveClass("ant-btn");
  });

  it("LoginPage_WrongPassword_ShowsErrorFromApiErrorCode", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            error: {
              code: "INVALID_CREDENTIALS",
              message: "invalid credentials",
            },
          }),
          { status: 401, headers: { "Content-Type": "application/json" } },
        ),
      ),
    );

    render(<LoginPage />);

    fireEvent.change(screen.getByLabelText("用户名"), {
      target: { value: "alice" },
    });
    fireEvent.change(screen.getByLabelText("密码"), {
      target: { value: "wrong" },
    });
    fireEvent.click(screen.getByRole("button", { name: "登录" }));

    expect(await screen.findByTestId("login-error")).toHaveTextContent(
      "用户名或密码错误",
    );
  });

  it("AuthStore_DoesNotPersistBotTokens", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            data: {
              access_token: "a1",
              refresh_token: "r1",
              user: { id: "u1", username: "alice", role: "admin" },
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      ),
    );

    await useAuth.getState().login("alice", "secret");

    expect(Object.keys(sessionStorage)).toEqual(["hub-auth"]);
    const persisted = sessionStorage.getItem("hub-auth") ?? "";
    expect(persisted).not.toContain("bot_");
    expect(persisted).not.toContain("ws_token");
    expect(persisted).not.toContain("freqtrade_");
  });

  it("LogoutClearsStorage", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            data: {
              access_token: "a1",
              refresh_token: "r1",
              user: { id: "u1", username: "alice", role: "admin" },
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      ),
    );

    await useAuth.getState().login("alice", "secret");
    useAuth.getState().logout();

    expect(sessionStorage.getItem("hub-auth")).toBeNull();
    expect(useAuth.getState().accessToken).toBeUndefined();
  });
});
