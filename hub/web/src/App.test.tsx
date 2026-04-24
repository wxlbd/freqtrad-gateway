import { render, screen } from "@testing-library/react";
import "@testing-library/jest-dom/vitest";
import { RouterProvider, createMemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createAppRoutes } from "./app/router";
import { useAuth } from "./features/auth/authStore";
import { stubBrowserLayout } from "./test/matchMedia";

describe("App", () => {
  beforeEach(() => {
    sessionStorage.clear();
    useAuth.getState().logout();
    stubBrowserLayout(vi);
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        new Response(JSON.stringify({ data: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("renders the authenticated Ant Design workbench shell", async () => {
    useAuth.setState({
      accessToken: "a1",
      refreshToken: "r1",
      user: {
        id: "admin",
        username: "admin",
        role: "admin",
      },
    });

    const router = createMemoryRouter(createAppRoutes(() => true), {
      initialEntries: ["/dashboard"],
    });

    render(<RouterProvider router={router} />);

    expect(await screen.findByTestId("app-shell")).toBeInTheDocument();
    expect(screen.getByTestId("main-navigation")).toBeInTheDocument();
    expect(screen.getByText("Freqtrade Hub")).toBeInTheDocument();
  });
});
