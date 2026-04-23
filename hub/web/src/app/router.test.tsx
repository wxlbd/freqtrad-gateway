import "@testing-library/jest-dom/vitest";

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { RouterProvider, createMemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { AppShell } from "./AppShell";
import { createAppRoutes } from "./router";
import { useAuth } from "../features/auth/authStore";

describe("router", () => {
  beforeEach(() => {
    sessionStorage.clear();
    useAuth.getState().logout();
    vi.restoreAllMocks();
  });

  it("router.tsx_ProtectedRouteRedirects", async () => {
    const router = createMemoryRouter(createAppRoutes(() => false), {
      initialEntries: ["/"],
    });

    render(
      <AppShell>
        <RouterProvider router={router} />
      </AppShell>,
    );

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

    render(
      <AppShell>
        <RouterProvider router={router} />
      </AppShell>,
    );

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
});
