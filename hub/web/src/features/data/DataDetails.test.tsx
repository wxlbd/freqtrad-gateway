import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { stubBrowserLayout } from "../../test/matchMedia";
import { DataSnapshotDetailPage } from "./DataSnapshotDetailPage";
import { LaunchManifestDetailPage } from "./LaunchManifestDetailPage";
import { PairlistDetailPage } from "./PairlistDetailPage";

describe("Data details", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
    globalThis.fetch = vi.fn(async (input) => {
      const url = String(input);

      if (url.endsWith("/data-snapshots/snap-1")) {
        return jsonResponse({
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
        });
      }

      if (url.endsWith("/pairlists/pair-1")) {
        return jsonResponse({
          id: "pair-1",
          source_type: "static",
          pair_count: 2,
          pairlist_ref: "pairlists/pair-1.json",
          pairs: ["BTC/USDT", "ETH/USDT"],
        });
      }

      if (url.endsWith("/launch-manifests/manifest-1")) {
        return jsonResponse({
          id: "manifest-1",
          config_ref: "s3://config/demo.json",
          data_snapshot_id: "snap-1",
          pairlist_snapshot_id: "pair-1",
          image_digest: "sha256:abc",
          target_freqtrade_version: "2026.3",
        });
      }

      return jsonResponse({});
    }) as typeof fetch;
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("DataSnapshotDetailPage_RendersSnapshotFields", async () => {
    renderDetail("/data/snapshots/snap-1");

    await waitFor(() => {
      expect(screen.getByTestId("data-snapshot-id")).toHaveTextContent("snap-1");
      expect(screen.getByTestId("data-snapshot-status")).toHaveTextContent("ready");
    });
  });

  it("PairlistDetailPage_RendersPairlistFields", async () => {
    renderDetail("/data/pairlists/pair-1");

    await waitFor(() => {
      expect(screen.getByTestId("pairlist-id")).toHaveTextContent("pair-1");
      expect(screen.getByTestId("pairlist-source-type")).toHaveTextContent("static");
      expect(screen.getByTestId("pairlist-pair-count")).toHaveTextContent("2");
    });
  });

  it("LaunchManifestDetailPage_RendersManifestFields", async () => {
    renderDetail("/data/launch-manifests/manifest-1");

    await waitFor(() => {
      expect(screen.getByTestId("launch-manifest-id")).toHaveTextContent("manifest-1");
      expect(screen.getByTestId("launch-manifest-config-ref")).toHaveTextContent("s3://config/demo.json");
      expect(screen.getByTestId("launch-manifest-target-version")).toHaveTextContent("2026.3");
    });
  });
});

function renderDetail(initialEntry: string) {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <Routes>
          <Route path="/data/snapshots/:id" element={<DataSnapshotDetailPage />} />
          <Route path="/data/pairlists/:id" element={<PairlistDetailPage />} />
          <Route path="/data/launch-manifests/:id" element={<LaunchManifestDetailPage />} />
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
