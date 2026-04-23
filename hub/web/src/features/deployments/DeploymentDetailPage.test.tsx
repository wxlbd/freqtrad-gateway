import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { DeploymentDetailPage } from "./DeploymentDetailPage";

describe("DeploymentDetailPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("DeploymentDetailPage_RendersManifestFields", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          data: {
            config_ref: "cfg-1",
            data_snapshot_id: "ds-1",
            pairlist_snapshot_id: "ps-1",
            image_digest: "sha256:abc",
            target_freqtrade_version: "2026.3",
            drift_status: "no_drift",
          },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    ) as typeof fetch;

    renderPage();

    await waitFor(() => {
      expect(screen.getByTestId("deployment-config-ref")).toHaveTextContent("cfg-1");
      expect(screen.getByTestId("deployment-image-digest")).toHaveTextContent("sha256:abc");
      expect(screen.getByTestId("deployment-target-version")).toHaveTextContent("2026.3");
    });
  });

  it("DeploymentDetailPage_DriftBannerVisibleWhenDrift", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          data: {
            config_ref: "cfg-1",
            data_snapshot_id: "ds-1",
            pairlist_snapshot_id: "ps-1",
            image_digest: "sha256:abc",
            target_freqtrade_version: "2026.3",
            drift_status: "drift",
          },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    ) as typeof fetch;

    renderPage();

    expect(await screen.findByRole("alert")).toHaveTextContent("检测到配置漂移");
  });

  it("DeploymentDetailPage_NoBannerWhenNoDrift", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          data: {
            config_ref: "cfg-1",
            data_snapshot_id: "ds-1",
            pairlist_snapshot_id: "ps-1",
            image_digest: "sha256:abc",
            target_freqtrade_version: "2026.3",
            drift_status: "no_drift",
          },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    ) as typeof fetch;

    renderPage();

    await waitFor(() => {
      expect(screen.queryByRole("alert")).toBeNull();
    });
  });
});

function renderPage() {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/deployments/dep-1"]}>
        <Routes>
          <Route path="/deployments/:id" element={<DeploymentDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
