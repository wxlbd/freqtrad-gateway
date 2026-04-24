import "@testing-library/jest-dom/vitest";

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { RouterProvider, createMemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createAppRoutes } from "./router";
import { useAuth } from "../features/auth/authStore";
import { stubBrowserLayout } from "../test/matchMedia";

describe("router", () => {
  beforeEach(() => {
    sessionStorage.clear();
    useAuth.getState().logout();
    vi.restoreAllMocks();
    vi.stubGlobal("AbortController", window.AbortController);
    vi.stubGlobal("Request", window.Request);
    stubBrowserLayout(vi);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("router.tsx_ProtectedRouteRedirects", async () => {
    const router = createMemoryRouter(createAppRoutes(() => false), {
      initialEntries: ["/"],
    });

    render(<RouterProvider router={router} />);

    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
    expect(screen.queryByTestId("protected-outlet")).not.toBeInTheDocument();
  });

  it("router.tsx_ProtectedRouteReactsToLoginState", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input) => {
        const url = String(input);

        if (url.endsWith("/auth/login")) {
          return new Response(
            JSON.stringify({
              data: {
                access_token: "a1",
                refresh_token: "r1",
                user: { id: "u1", username: "alice", role: "admin" },
              },
            }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          );
        }

        if (url.endsWith("/aggregate/open-trades")) {
          return new Response(JSON.stringify({ data: { total: 1 } }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }

        if (url.endsWith("/aggregate/profit")) {
          return new Response(JSON.stringify({ data: { profit_pct: 2.5 } }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }

        return new Response(JSON.stringify({ data: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );

    const router = createMemoryRouter(createAppRoutes(), {
      initialEntries: ["/"],
    });

    render(<RouterProvider router={router} />);

    fireEvent.change(screen.getByLabelText("用户名"), {
      target: { value: "alice" },
    });
    fireEvent.change(screen.getByLabelText("密码"), {
      target: { value: "secret" },
    });
    fireEvent.click(screen.getByRole("button", { name: "登录" }));

    await waitFor(() => {
      expect(screen.getByTestId("protected-outlet")).toBeInTheDocument();
    });
  });

  it("router.tsx_BotRootShowsOverviewWorkspace", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input) => {
        const url = String(input);

        if (url.endsWith("/bots")) {
          return new Response(
            JSON.stringify({
              data: [
                {
                  id: "bot-1",
                  name: "compose-bot",
                  mode: "trade_dry",
                  state: "online",
                  version: "2026.3",
                },
              ],
            }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          );
        }

        if (url.endsWith("/bots/bot-1/config")) {
          return new Response(
            JSON.stringify({
              data: {
                state: "running",
                strategy: "ComposeSampleStrategy",
                timeframe: "5m",
              },
            }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          );
        }

        if (url.endsWith("/bots/bot-1/status")) {
          return new Response(JSON.stringify({ data: [] }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }

        if (url.endsWith("/bots/bot-1/profit")) {
          return new Response(JSON.stringify({ data: { profit_all_percent: 0 } }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }

        return new Response(JSON.stringify({ data: { locks: [] } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );

    useAuth.setState({
      accessToken: "a1",
      refreshToken: "r1",
      user: {
        id: "u1",
        username: "alice",
        role: "admin",
      },
    });

    const router = createMemoryRouter(createAppRoutes(), {
      initialEntries: ["/bots/bot-1"],
    });

    render(<RouterProvider router={router} />);

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/bots/bot-1");
      expect(screen.getByTestId("bot-workspace-title")).toHaveTextContent("compose-bot");
      expect(screen.getByTestId("bot-open-trades")).toHaveTextContent("0");
    });
  });

  it("router.tsx_SettingsRouteExists", async () => {
    useAuth.setState({
      accessToken: "a1",
      refreshToken: "r1",
      user: {
        id: "u1",
        username: "alice",
        role: "admin",
      },
    });

    const router = createMemoryRouter(createAppRoutes(), {
      initialEntries: ["/settings"],
    });

    render(<RouterProvider router={router} />);

    expect(await screen.findByTestId("settings-page")).toBeInTheDocument();
  });

  it("router.tsx_DataRouteExists", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        new Response(JSON.stringify({ data: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
    useAuth.setState({
      accessToken: "a1",
      refreshToken: "r1",
      user: {
        id: "u1",
        username: "alice",
        role: "admin",
      },
    });

    const router = createMemoryRouter(createAppRoutes(), {
      initialEntries: ["/data"],
    });

    render(<RouterProvider router={router} />);

    expect(await screen.findByTestId("data-center-page")).toBeInTheDocument();
  });
});
