import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import type { Envelope } from "../../lib/ws/client";
import { stubBrowserLayout } from "../../test/matchMedia";
import { BotChartsPage } from "./BotChartsPage";
import { BotDetailPage } from "./BotDetailPage";
import { BotOverviewPage } from "./BotOverviewPage";
import { BotTradesPage } from "./BotTradesPage";

describe("BotDetailPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("BotDetailPage_OverviewRendersWorkspaceAndSummary", async () => {
    globalThis.fetch = mockBotWorkspaceFetch();

    renderBotWorkspace("/bots/bot-1/overview", { subscribe: vi.fn(() => () => undefined) });

    await waitFor(() => {
      expect(screen.getByTestId("bot-workspace-title")).toHaveTextContent("compose-bot");
      expect(screen.getByTestId("bot-connectivity-state")).toHaveTextContent("online");
      expect(screen.getByTestId("bot-runtime-state")).toHaveTextContent("running");
      expect(screen.getByTestId("bot-open-trades")).toHaveTextContent("1");
      expect(screen.getByTestId("bot-profit-pct")).toHaveTextContent("12.5%");
      expect(screen.getByTestId("bot-trade-row-1")).toBeInTheDocument();
      expect(screen.getByTestId("bot-lock-row-lock-1")).toBeInTheDocument();
    });
  });

  it("BotDetailPage_TradesRouteShowsOpenTradeTable", async () => {
    globalThis.fetch = mockBotWorkspaceFetch();

    renderBotWorkspace("/bots/bot-1/trades", { subscribe: vi.fn(() => () => undefined) });

    await waitFor(() => {
      expect(screen.getByTestId("bot-trades-table")).toBeInTheDocument();
      expect(screen.getByTestId("bot-trade-row-1")).toHaveTextContent("BTC/USDT");
    });
  });

  it("BotDetailPage_ChartsRouteShowsCandlesAndEvents", async () => {
    let emit: ((event: Envelope) => void) | undefined;
    globalThis.fetch = mockBotWorkspaceFetch();

    renderBotWorkspace("/bots/bot-1/charts", {
      subscribe: vi.fn((_botIds, onMsg) => {
        emit = onMsg;
        return () => undefined;
      }),
    });

    await waitFor(() => {
      expect(screen.getByTestId("bot-candles-chart")).toBeInTheDocument();
    });

    act(() => {
      emit?.({
        type: "entry",
        bot_id: "bot-1",
        event_id: "evt-1",
        event_seq: 1,
        ts: "2026-04-23T00:00:00Z",
        data: { pair: "BTC/USDT" },
      });
    });

    await waitFor(() => {
      expect(screen.getByTestId("bot-event-row-evt-1")).toBeInTheDocument();
    });
  });

  it("BotDetailPage_ShowsAuthExpiredBanner", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/bots")) {
        return jsonResponse([
          { id: "bot-1", name: "compose-bot", mode: "trade_dry", state: "auth_expired", version: "2026.3" },
        ]);
      }

      if (url.endsWith("/bots/bot-1/config")) {
        return jsonResponse({ state: "stopped", strategy: "ComposeSampleStrategy", timeframe: "5m" });
      }

      if (url.endsWith("/bots/bot-1/status")) {
        return new Response(
          JSON.stringify({
            error: { code: "BOT_AUTH_EXPIRED", message: "expired", request_id: "req-1" },
          }),
          { status: 401, headers: { "Content-Type": "application/json" } },
        );
      }

      if (url.endsWith("/bots/bot-1/profit")) {
        return jsonResponse({ profit_all_percent: 0 });
      }

      return jsonResponse({ locks: [] });
    }) as typeof fetch;

    renderBotWorkspace("/bots/bot-1/overview", { subscribe: vi.fn(() => () => undefined) });

    expect(await screen.findByRole("alert")).toHaveTextContent("需要重新授权");
  });
});

function renderBotWorkspace(
  initialEntry: string,
  wsClient: { subscribe: (botIds: string[], onMsg: (event: Envelope) => void) => () => void },
) {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <Routes>
          <Route path="/bots/:id" element={<BotDetailPage wsClient={wsClient} />}>
            <Route path="overview" element={<BotOverviewPage wsClient={wsClient} />} />
            <Route path="trades" element={<BotTradesPage wsClient={wsClient} />} />
            <Route path="charts" element={<BotChartsPage wsClient={wsClient} />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockBotWorkspaceFetch() {
  return vi.fn(async (input) => {
    const url = String(input);

    if (url.endsWith("/bots")) {
      return jsonResponse([
        {
          id: "bot-1",
          name: "compose-bot",
          mode: "trade_dry",
          state: "online",
          version: "2026.3",
          api_version: "2.47",
          force_entry_on: false,
          freqai_enabled: false,
        },
      ]);
    }

    if (url.endsWith("/bots/bot-1/config")) {
      return jsonResponse({
        state: "running",
        strategy: "ComposeSampleStrategy",
        timeframe: "5m",
        max_open_trades: 1,
        version: "2026.3",
      });
    }

    if (url.endsWith("/bots/bot-1/status")) {
      return jsonResponse([
        { trade_id: 1, pair: "BTC/USDT", amount: 0.1, open_rate: 65000, profit_pct: 1.2 },
      ]);
    }

    if (url.endsWith("/bots/bot-1/profit")) {
      return jsonResponse({ profit_all_percent: 12.5 });
    }

    if (url.includes("/bots/bot-1/candles")) {
      return jsonResponse({
        pair: "BTC/USDT",
        timeframe: "5m",
        candles: [
          [1713830400000, 65000, 65100, 64900, 65050, 10],
          [1713830700000, 65050, 65200, 65010, 65180, 11],
        ],
      });
    }

    return jsonResponse({
      locks: [{ id: "lock-1", pair: "BTC/USDT", reason: "cooldown" }],
    });
  }) as typeof fetch;
}

function jsonResponse(data: unknown) {
  return new Response(JSON.stringify({ data }), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}
