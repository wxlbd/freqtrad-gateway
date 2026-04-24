import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { stubBrowserLayout } from "../../test/matchMedia";
import { DashboardPage } from "./DashboardPage";

function LocationProbe() {
  const location = useLocation();
  return <div data-testid="current-path">{location.pathname}</div>;
}

describe("DashboardPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.useRealTimers();
  });

  it("DashboardPage_RendersAggregateCards", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/aggregate/open-trades")) {
        return new Response(JSON.stringify({ data: { total: 8 } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }

      if (url.endsWith("/aggregate/profit")) {
        return new Response(JSON.stringify({ data: { profit_pct: 12.5 } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }

      return new Response(JSON.stringify({ data: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }) as typeof fetch;

    render(
      <QueryClientProvider client={createQueryClient()}>
        <MemoryRouter>
          <DashboardPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("aggregate-open-trades")).toHaveTextContent(
        "8",
      );
      expect(screen.getByTestId("aggregate-profit-pct")).toHaveTextContent(
        "12.5%",
      );
    });
  });

  it("DashboardPage_RendersAntDesignWorkbench", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/aggregate/open-trades")) {
        return new Response(JSON.stringify({ data: { total: 3 } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }

      if (url.endsWith("/aggregate/profit")) {
        return new Response(JSON.stringify({ data: { profit_pct: 4.2 } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }

      return new Response(
        JSON.stringify({
          data: [{ id: "bot-1", name: "dryrun-a", mode: "trade_dry", state: "online" }],
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }) as typeof fetch;

    render(
      <QueryClientProvider client={createQueryClient()}>
        <MemoryRouter>
          <DashboardPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByTestId("dashboard-page")).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "Bot 状态" })).toBeInTheDocument();
    expect(screen.getByText("状态巡检")).toBeInTheDocument();
  });

  it("DashboardPage_RendersBotRows", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/bots")) {
        return new Response(
          JSON.stringify({
            data: [
              { id: "bot-1", name: "Bot 1", mode: "trade_dry", state: "online", version: "2026.3" },
              { id: "bot-2", name: "Bot 2", mode: "trade_live", state: "offline", version: "2026.3" },
            ],
          }),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }

      return new Response(JSON.stringify({ data: { total: 0 } }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }) as typeof fetch;

    render(
      <QueryClientProvider client={createQueryClient()}>
        <MemoryRouter>
          <DashboardPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByTestId("bot-row-bot-1")).toBeInTheDocument();
    expect(await screen.findByTestId("bot-row-bot-2")).toBeInTheDocument();
  });

  it("DashboardPage_RowClickNavigatesToBotDetail", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/bots")) {
        return new Response(
          JSON.stringify({
            data: [
              { id: "bot-1", name: "Bot 1", mode: "trade_dry", state: "online", version: "2026.3" },
            ],
          }),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }

      return new Response(JSON.stringify({ data: { total: 0 } }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }) as typeof fetch;

    render(
      <QueryClientProvider client={createQueryClient()}>
        <MemoryRouter initialEntries={["/"]}>
          <Routes>
            <Route path="/" element={<DashboardPage />} />
            <Route path="/bots/:id/overview" element={<LocationProbe />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    fireEvent.click(await screen.findByTestId("bot-row-bot-1"));

    await waitFor(() => {
      expect(screen.getByTestId("current-path")).toHaveTextContent("/bots/bot-1/overview");
    });
  });

  it("DashboardPage_RefetchOnIntervalMocked", async () => {
    vi.useFakeTimers();
    let openTradesCalls = 0;
    let profitCalls = 0;

    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/aggregate/open-trades")) {
        openTradesCalls += 1;
        return new Response(JSON.stringify({ data: { total: 8 } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }

      if (url.endsWith("/aggregate/profit")) {
        profitCalls += 1;
        return new Response(JSON.stringify({ data: { profit_pct: 12.5 } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }

      return new Response(JSON.stringify({ data: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }) as typeof fetch;

    render(
      <QueryClientProvider client={createQueryClient()}>
        <MemoryRouter>
          <DashboardPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });

    expect(openTradesCalls).toBe(1);
    expect(profitCalls).toBe(1);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
      await vi.advanceTimersByTimeAsync(0);
    });

    expect(openTradesCalls).toBe(2);
    expect(profitCalls).toBe(2);
  }, 10_000);
});
