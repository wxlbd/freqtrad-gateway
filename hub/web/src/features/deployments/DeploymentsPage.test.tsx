import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { DeploymentsPage } from "./DeploymentsPage";

describe("DeploymentsPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("DeploymentsPage_TabFilter", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ data: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    globalThis.fetch = fetchMock as typeof fetch;

    renderPage();

    fireEvent.click(screen.getByTestId("deployments-tab-live"));

    await waitFor(() => {
      const requestedUrls = fetchMock.mock.calls.map(([input]) => String(input));
      expect(requestedUrls.some((url) => url.includes("mode=live"))).toBe(true);
      expect(screen.getByTestId("current-search")).toHaveTextContent("mode=live");
    });
  });

  it("DeploymentsPage_RendersRows", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          data: [
            {
              deployment_id: "dep-1",
              target_bot: "bot-a",
              launch_manifest_id: "lm-1",
              drift_status: "no_drift",
              created_at: "2026-04-22T00:00:00Z",
              created_by: "alice",
            },
          ],
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    ) as typeof fetch;

    renderPage();

    expect(await screen.findByTestId("deployment-row-dep-1")).toBeInTheDocument();
  });

  it("DeploymentsPage_EmptyStateVisibleWhenNoRows", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ data: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    ) as typeof fetch;

    renderPage();

    expect(await screen.findByTestId("deployments-empty")).toHaveTextContent("暂无部署记录");
  });
});

function renderPage() {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/deployments"]}>
        <Routes>
          <Route
            path="/deployments"
            element={
              <>
                <DeploymentsPage />
                <SearchProbe />
              </>
            }
          />
          <Route path="/deployments/:id" element={<div data-testid="deployment-detail" />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function SearchProbe() {
  const location = useLocation();
  return <div data-testid="current-search">{location.search}</div>;
}
