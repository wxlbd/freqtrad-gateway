import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Outlet, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { stubBrowserLayout } from "../../test/matchMedia";
import type { BotWorkspaceContextValue } from "../bots/BotDetailPage";
import { FreqAIPage } from "./FreqAIPage";

describe("FreqAIPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("FreqAIPage_ShowsEmptyStateWhenDisabled", async () => {
    globalThis.fetch = vi.fn(async () =>
      new Response(
        JSON.stringify({
          error: { code: "FEATURE_NOT_ENABLED", message: "FreqAI is not enabled for this bot." },
        }),
        { status: 409, headers: { "Content-Type": "application/json" } },
      ),
    ) as typeof fetch;

    renderPage();

    expect(await screen.findByTestId("freqai-empty")).toHaveTextContent("本 Bot 未启用 FreqAI");
    expect(screen.getByText("freqai.enabled=true")).toBeInTheDocument();
    expect(screen.getByText("self.freqai.start(...)")).toBeInTheDocument();
    expect(screen.getByText("%%*")).toBeInTheDocument();
  });

  it("FreqAIPage_RendersCapabilityFields", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);
      const data = url.endsWith("/summary")
        ? { enabled: true, live_retrain_hours: 24, identifier: "btc-1", target_columns: ["&s-up"] }
        : {};

      return new Response(JSON.stringify({ data }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }) as typeof fetch;

    renderPage();

    await waitFor(() => {
      expect(screen.getByTestId("freqai-live-retrain-hours")).toHaveTextContent("24");
      expect(screen.getByTestId("freqai-identifier")).toHaveTextContent("btc-1");
      expect(screen.getByTestId("freqai-target-column-0")).toHaveTextContent("&s-up");
      expect(screen.getByText("ComposeSampleStrategy")).toBeInTheDocument();
      expect(screen.getByText("trade_dry")).toBeInTheDocument();
      expect(screen.getByText("5m")).toBeInTheDocument();
    });
  });

  it("FreqAIPage_DoesNotRenderPercentColumns", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/summary")) {
        return new Response(
          JSON.stringify({
            data: {
              enabled: true,
              live_retrain_hours: 24,
              identifier: "btc-1",
              target_columns: ["&s-up"],
              feature_columns: ["%-rsi"],
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }

      if (url.endsWith("/features")) {
        return new Response(JSON.stringify({ data: { feature_columns: [] } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }

      return new Response(JSON.stringify({ data: {} }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }) as typeof fetch;

    renderPage();

    await waitFor(() => {
      expect(document.body.textContent).not.toContain("%-rsi");
    });
  });

  it("FreqAIPage_FeaturesDoesNotRenderRawPercentColumns", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/summary")) {
        return new Response(
          JSON.stringify({
            data: { enabled: true, live_retrain_hours: 24, identifier: "btc-1", target_columns: ["&s-up"] },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }

      if (url.endsWith("/features")) {
        return new Response(JSON.stringify({ data: { feature_columns: ["%%-rsi"] } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }

      return new Response(JSON.stringify({ data: {} }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }) as typeof fetch;

    renderPage();

    expect(await screen.findByText("%%-rsi")).toBeInTheDocument();
    expect(screen.queryByText("%-rsi")).toBeNull();
  });
});

function renderPage() {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/bots/bot-1/freqai"]}>
        <Routes>
          <Route path="/bots/:id" element={<Outlet context={buildWorkspaceContext()} />}>
            <Route path="freqai" element={<FreqAIPage />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function buildWorkspaceContext(): BotWorkspaceContextValue {
  return {
    botId: "bot-1",
    bot: {
      id: "bot-1",
      name: "compose-bot",
      mode: "trade_dry",
      state: "online",
      version: "2026.3",
      freqai_enabled: false,
    },
    runtimeConfig: {
      state: "stopped",
      strategy: "ComposeSampleStrategy",
      timeframe: "5m",
      max_open_trades: 1,
    },
    trades: [],
    locks: [],
    profit: undefined,
    events: [],
    authExpired: false,
  };
}
