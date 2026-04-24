import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { stubBrowserLayout } from "../../test/matchMedia";
import { BacktestsPage } from "./BacktestsPage";

function LocationProbe() {
  const location = useLocation();
  return <div data-testid="current-path">{location.pathname}</div>;
}

describe("BacktestsPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("BacktestsPage_RendersRowsAndStatusBadge", async () => {
    mockBacktestsFetch([
      { task_id: "task-1", strategy: "SampleStrategy", status: "completed", publishable: true },
      { task_id: "task-2", strategy: "MeanReversion", status: "queued", publishable: false },
    ]);

    renderBacktestsPage();

    expect(await screen.findByTestId("backtest-row-task-1")).toBeInTheDocument();
    expect(screen.getByTestId("backtest-status-task-1")).toHaveTextContent("completed");
  });

  it("BacktestsPage_RowClickNavigatesToDetail", async () => {
    mockBacktestsFetch([
      { task_id: "task-1", strategy: "SampleStrategy", status: "completed", publishable: true },
    ]);

    renderBacktestsPage();

    fireEvent.click(await screen.findByTestId("backtest-row-task-1"));

    await waitFor(() => {
      expect(screen.getByTestId("current-path")).toHaveTextContent("/backtests/task-1");
    });
  });

  it("BacktestsPage_EmptyStateVisibleWhenNoRows", async () => {
    mockBacktestsFetch([]);

    renderBacktestsPage();

    expect(await screen.findByTestId("backtest-empty")).toHaveTextContent("暂无回测任务");
  });

  it("BacktestsPage_CreateWizardSubmitsBacktest", async () => {
    const fetchMock = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
      if (init?.method === "POST") {
        return jsonResponse({ task_id: "task-1", status: "queued" }, 201);
      }

      return jsonResponse([]);
    });
    globalThis.fetch = fetchMock as typeof fetch;

    renderBacktestsPage();

    fireEvent.click(await screen.findByTestId("backtest-create"));
    fireEvent.change(screen.getByLabelText("Launch Manifest ID"), {
      target: { value: "11111111-1111-1111-1111-111111111111" },
    });
    fireEvent.change(screen.getByLabelText("Data Snapshot ID"), {
      target: { value: "22222222-2222-2222-2222-222222222222" },
    });
    fireEvent.change(screen.getByLabelText("Strategy Ref"), {
      target: { value: "s3://strategy" },
    });
    fireEvent.click(screen.getByText("提交回测"));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining("/api/hub/v1/backtests"),
        expect.objectContaining({ method: "POST" }),
      );
    });
  });
});

function renderBacktestsPage() {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/backtests"]}>
        <Routes>
          <Route path="/backtests" element={<BacktestsPage />} />
          <Route path="/backtests/:taskId" element={<LocationProbe />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockBacktestsFetch(items: unknown[]) {
  globalThis.fetch = vi.fn(async () => jsonResponse(items)) as typeof fetch;
}

function jsonResponse(data: unknown, status = 200) {
  return new Response(JSON.stringify({ data }), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
