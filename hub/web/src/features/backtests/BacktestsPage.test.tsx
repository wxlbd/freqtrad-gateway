import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { BacktestsPage } from "./BacktestsPage";

function LocationProbe() {
  const location = useLocation();
  return <div data-testid="current-path">{location.pathname}</div>;
}

describe("BacktestsPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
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
  globalThis.fetch = vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ data: items }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  ) as typeof fetch;
}
