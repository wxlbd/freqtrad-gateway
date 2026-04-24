import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { stubBrowserLayout } from "../../test/matchMedia";
import { useAuth } from "../auth/authStore";
import { BacktestDetailPage } from "./BacktestDetailPage";

function LocationProbe() {
  const location = useLocation();
  return <div data-testid="current-path">{location.pathname}</div>;
}

describe("BacktestDetailPage", () => {
  const originalFetch = globalThis.fetch;
  const originalConfirm = globalThis.confirm;

  beforeEach(() => {
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
    useAuth.setState({ user: undefined, accessToken: undefined, refreshToken: undefined });
    globalThis.confirm = vi.fn(() => true);
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    globalThis.confirm = originalConfirm;
  });

  it("BacktestDetailPage_RendersPublishability", async () => {
    mockFetchSequence({
      publishability: { status: "not_publishable", reason: "quality_gate_failed" },
      gates: [
        { gate_type: "lookahead", status: "failed" },
        { gate_type: "recursive", status: "passed" },
      ],
    });

    renderPage();

    await waitFor(() => {
      expect(screen.getByTestId("publishability-status")).toHaveTextContent(
        "not_publishable",
      );
      expect(screen.getByTestId("publishability-reason")).toHaveTextContent(
        "quality_gate_failed",
      );
    });
  });

  it("BacktestDetailPage_PublishButton_DisabledWhenNotPublishable", async () => {
    const fetchMock = mockFetchSequence({
      publishability: { status: "not_publishable", reason: "quality_gate_failed" },
      gates: [
        { gate_type: "lookahead", status: "failed" },
        { gate_type: "recursive", status: "passed" },
      ],
    });

    renderPage();

    const button = await screen.findByTestId("publish-dry-run");
    expect(button).toBeDisabled();
    fireEvent.click(button);

    const requestedUrls = fetchMock.mock.calls.map(([input]) => String(input));
    expect(requestedUrls.some((url) => url.includes("/publish/dry-run"))).toBe(false);
  });

  it("BacktestDetailPage_OverrideVisibleOnlyForAdmin", async () => {
    useAuth.setState({
      user: { id: "u1", username: "viewer", role: "viewer" },
      accessToken: "token",
      refreshToken: "refresh",
    });

    mockFetchSequence({
      publishability: { status: "publishable", reason: "" },
      gates: [
        { gate_type: "lookahead", status: "passed" },
        { gate_type: "recursive", status: "passed" },
      ],
    });

    renderPage();

    expect(await screen.findByTestId("publishability-status")).toBeInTheDocument();
    expect(screen.queryByTestId("gate-override-lookahead")).toBeNull();
  });

  it("BacktestDetailPage_PublishSuccessNavigatesToDeployment", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/backtests/task-1")) {
        return jsonResponse(buildBacktestDetail());
      }
      if (url.includes("/backtests/task-1/validations")) {
        return jsonResponse({
          publishability: { status: "publishable", reason: "" },
          gates: [
            { gate_type: "lookahead", status: "passed" },
            { gate_type: "recursive", status: "passed" },
          ],
        });
      }
      if (url.includes("/bots")) {
        return jsonResponse([
          { id: "bot-dry-1", name: "dry-a", mode: "trade_dry", state: "offline" },
          { id: "bot-live-1", name: "live-a", mode: "trade_live", state: "offline" },
        ]);
      }
      if (url.includes("/backtests/task-1/publish/dry-run")) {
        expect(init?.headers).toBeDefined();
        const headers = new Headers(init?.headers);
        expect(headers.get("Idempotency-Key")).toBeTruthy();
        expect(headers.get("Content-Type")).toBe("application/json");
        expect(init?.body).toBe(JSON.stringify({ target_bot_id: "bot-dry-1" }));
        return jsonResponse({ deployment_id: "dep-1" });
      }
      throw new Error(`unexpected url: ${url}`);
    });
    globalThis.fetch = fetchMock as typeof fetch;

    renderPage();

    const button = await screen.findByTestId("publish-dry-run");
    await waitFor(() => {
      expect(button).not.toBeDisabled();
    });
    fireEvent.click(button);

    await waitFor(() => {
      expect(screen.getByTestId("current-path")).toHaveTextContent("/deployments/dep-1");
    });
  });

  it("BacktestDetailPage_LivePublishRequiresConfirmPhrase", async () => {
    useAuth.setState({
      user: { id: "u1", username: "admin", role: "admin" },
      accessToken: "token",
      refreshToken: "refresh",
    });
    const fetchMock = mockFetchSequence({
      publishability: { status: "publishable", reason: "" },
      gates: [
        { gate_type: "lookahead", status: "passed" },
        { gate_type: "recursive", status: "passed" },
      ],
    });

    renderPage();

    const button = await screen.findByTestId("publish-live");
    await waitFor(() => expect(button).not.toBeDisabled());
    fireEvent.click(button);
    fireEvent.change(screen.getByLabelText("确认词"), {
      target: { value: "WRONG" },
    });
    fireEvent.click(screen.getByRole("button", { name: "确认发布" }));

    expect(await screen.findByText("请输入 PUBLISH LIVE")).toBeInTheDocument();
    const requestedUrls = fetchMock.mock.calls.map(([input]) => String(input));
    expect(requestedUrls.some((url) => url.includes("/publish/live"))).toBe(false);
  });
});

function renderPage() {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/backtests/task-1"]}>
        <Routes>
          <Route path="/backtests/:taskId" element={<BacktestDetailPage />} />
          <Route path="/deployments/:id" element={<LocationProbe />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockFetchSequence(validations: unknown) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input);
    if (url.includes("/validations")) {
      return jsonResponse(validations);
    }
    if (url.endsWith("/backtests/task-1")) {
      return jsonResponse(buildBacktestDetail());
    }
    if (url.includes("/bots")) {
      return jsonResponse([
        { id: "bot-dry-1", name: "dry-a", mode: "trade_dry", state: "offline" },
        { id: "bot-live-1", name: "live-a", mode: "trade_live", state: "offline" },
      ]);
    }
    throw new Error(`unexpected url: ${url}`);
  });
  globalThis.fetch = fetchMock as typeof fetch;
  return fetchMock;
}

function buildBacktestDetail() {
  return {
    task_id: "task-1",
    task_type: "backtest",
    status: "completed",
    launch_manifest_id: "manifest-1",
    data_snapshot_id: "data-1",
    strategy_ref: "s3://strategy",
    events: [
      { event_seq: 1, phase: "queued", progress_pct: 10, message: "queued" },
      { event_seq: 2, phase: "completed", progress_pct: 100, message: "done" },
    ],
    result: {
      metrics: { total_trades: 8, profit_total_pct: 12.5 },
      artifact_prefix: "s3://artifacts/task-1",
    },
  };
}

function jsonResponse(data: unknown) {
  return new Response(JSON.stringify({ data }), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}
