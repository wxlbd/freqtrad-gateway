import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "../../lib/api/client";
import type { Envelope } from "../../lib/ws/client";
import { createQueryClient } from "../../app/query-client";
import { BotDetailPage } from "./BotDetailPage";

describe("BotDetailPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("BotDetailPage_RendersStatusAndLocks", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/bots/bot-1/status")) {
        return jsonResponse([{ trade_id: 1, pair: "BTC/USDT" }]);
      }

      if (url.endsWith("/bots/bot-1/count")) {
        return jsonResponse({ current: 1, max: 5, total_stake: 1000 });
      }

      if (url.endsWith("/bots/bot-1/profit")) {
        return jsonResponse({ profit_all_percent: 12.5 });
      }

      return jsonResponse({ locks: [{ id: "lock-1", pair: "BTC/USDT", reason: "cooldown" }, { id: "lock-2", pair: "ETH/USDT", reason: "cooldown" }] });
    }) as typeof fetch;

    renderBotDetail({ subscribe: vi.fn(() => () => undefined) });

    await waitFor(() => {
      expect(screen.getByTestId("bot-open-trades")).toHaveTextContent("1");
      expect(screen.getByTestId("bot-status")).toHaveTextContent("running");
      expect(screen.getByTestId("bot-profit-pct")).toHaveTextContent("12.5%");
      expect(screen.getByTestId("bot-lock-row-lock-1")).toBeInTheDocument();
    });
  });

  it("BotDetailPage_WSUpdateTriggersRefetch", async () => {
    let statusCalls = 0;
    let profitCalls = 0;
    let emit: ((event: Envelope) => void) | undefined;

    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/bots/bot-1/status")) {
        statusCalls += 1;
        return jsonResponse([{ trade_id: 1, pair: "BTC/USDT" }]);
      }

      if (url.endsWith("/bots/bot-1/count")) {
        return jsonResponse({ current: 1, max: 5, total_stake: 1000 });
      }

      if (url.endsWith("/bots/bot-1/profit")) {
        profitCalls += 1;
        return jsonResponse({ profit_all_percent: 12.5 });
      }

      return jsonResponse({ locks: [] });
    }) as typeof fetch;

    renderBotDetail({
      subscribe: vi.fn((_botIds, onMsg) => {
        emit = onMsg;
        return () => undefined;
      }),
    });

    await waitFor(() => {
      expect(statusCalls).toBe(1);
      expect(profitCalls).toBe(1);
    });

    emit?.({
      type: "entry",
      bot_id: "bot-1",
      event_id: "evt-1",
      event_seq: 1,
      ts: "2026-04-22T00:00:00Z",
      data: {},
    });

    await waitFor(() => {
      expect(statusCalls).toBe(2);
      expect(profitCalls).toBe(2);
    });
  });

  it("BotDetailPage_ShowsAuthExpiredBanner", async () => {
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/bots/bot-1/status")) {
        return new Response(
          JSON.stringify({
            error: { code: "BOT_AUTH_EXPIRED", message: "expired", request_id: "req-1" },
          }),
          { status: 401, headers: { "Content-Type": "application/json" } },
        );
      }

      return jsonResponse({});
    }) as typeof fetch;

    renderBotDetail({ subscribe: vi.fn(() => () => undefined) });

    expect(await screen.findByRole("alert")).toHaveTextContent("需要重新授权");
  });
});

function renderBotDetail(wsClient: { subscribe: (botIds: string[], onMsg: (event: Envelope) => void) => () => void }) {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/bots/bot-1"]}>
        <Routes>
          <Route path="/bots/:id" element={<BotDetailPage wsClient={wsClient} />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function jsonResponse(data: unknown) {
  return new Response(JSON.stringify({ data }), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}
