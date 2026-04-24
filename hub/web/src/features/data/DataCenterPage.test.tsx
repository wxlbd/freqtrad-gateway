import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { stubBrowserLayout } from "../../test/matchMedia";
import { DataCenterPage } from "./DataCenterPage";

describe("DataCenterPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("DataCenterPage_RendersSnapshotRows", async () => {
    globalThis.fetch = vi.fn(async () => jsonResponse([buildSnapshot()])) as typeof fetch;

    renderPage();

    expect(await screen.findByTestId("data-snapshot-row-snap-1")).toBeInTheDocument();
    expect(screen.getByText("binance")).toBeInTheDocument();
    expect(screen.getByText("ready")).toBeInTheDocument();
  });

  it("DataCenterPage_ResolvePairlistSubmitsPairs", async () => {
    const fetchMock = vi.fn(async (input, init) => {
      const url = String(input);

      if (url.endsWith("/pairlists/resolve")) {
        return jsonResponse({ id: "pair-2", source_type: "static", pair_count: 2 });
      }

      return jsonResponse([]);
    }) as typeof fetch;
    globalThis.fetch = fetchMock;

    renderPage();

    fireEvent.click(await screen.findByRole("tab", { name: "Pairlist 解析" }));
    fireEvent.change(screen.getByLabelText("Pairs"), {
      target: { value: "BTC/USDT\nETH/USDT" },
    });
    fireEvent.click(screen.getByTestId("pairlist-resolve-submit"));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining("/api/hub/v1/pairlists/resolve"),
        expect.objectContaining({ method: "POST" }),
      );
      expect(screen.getByText("pair-2")).toBeInTheDocument();
    });
  });
});

function renderPage() {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter>
        <DataCenterPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function buildSnapshot() {
  return {
    id: "snap-1",
    exchange: "binance",
    trading_mode: "spot",
    timeframes: ["5m"],
    candle_types: ["spot"],
    timerange: "20240101-",
    pairlist_snapshot_id: "pair-1",
    startup_buffer_candles: 30,
    status: "ready",
    datadir_ref: "s3://data",
    created_at: "2026-04-24T00:00:00Z",
  };
}

function jsonResponse(data: unknown) {
  return new Response(JSON.stringify({ data }), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}
