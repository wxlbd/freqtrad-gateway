import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { FreqAIPage } from "./FreqAIPage";

describe("FreqAIPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("FreqAIPage_ShowsEmptyStateWhenDisabled", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          error: { code: "FEATURE_NOT_ENABLED", message: "FreqAI is not enabled for this bot." },
        }),
        { status: 409, headers: { "Content-Type": "application/json" } },
      ),
    ) as typeof fetch;

    renderPage();

    expect(await screen.findByTestId("freqai-empty")).toHaveTextContent("本 Bot 未启用 FreqAI");
  });

  it("FreqAIPage_RendersCapabilityFields", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          data: { enabled: true, live_retrain_hours: 24, identifier: "btc-1", target_columns: ["&s-up"] },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    ) as typeof fetch;

    renderPage();

    await waitFor(() => {
      expect(screen.getByTestId("freqai-live-retrain-hours")).toHaveTextContent("24");
      expect(screen.getByTestId("freqai-identifier")).toHaveTextContent("btc-1");
      expect(screen.getByTestId("freqai-target-column-0")).toHaveTextContent("&s-up");
    });
  });

  it("FreqAIPage_DoesNotRenderPercentColumns", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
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
      ),
    ) as typeof fetch;

    renderPage();

    await waitFor(() => {
      expect(document.body.textContent).not.toContain("%-rsi");
    });
  });
});

function renderPage() {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/bots/bot-1/freqai"]}>
        <Routes>
          <Route path="/bots/:id/freqai" element={<FreqAIPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
