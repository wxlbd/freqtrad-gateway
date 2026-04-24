import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Outlet, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { stubBrowserLayout } from "../../test/matchMedia";
import type { BotWorkspaceContextValue } from "../bots/BotDetailPage";
import { RuntimeConfigPage } from "./RuntimeConfigPage";

describe("RuntimeConfigPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
    stubBrowserLayout(vi);
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("RuntimeConfigPage_InformativePairsIsDisabled", async () => {
    renderPageWithFetch(mockSuccessFetch({ diff: [] }));

    openRuntimeFieldSelect();

    await waitFor(() => {
      const option = screen.getByTestId("blocked-option-informative_pairs").closest(".ant-select-item-option");
      expect(option).toHaveClass("ant-select-item-option-disabled");
      expect(screen.getByTestId("blocked-field-informative_pairs")).toBeInTheDocument();
    });
  });

  it("RuntimeConfigPage_SubmitShowsDiff", async () => {
    const fetchMock = mockSuccessFetch({
      diff: [{ path: "timeframe", before: "5m", after: "15m" }],
      config_ref: "s3://config/demo.json",
    });
    renderPageWithFetch(fetchMock);

    fireEvent.change(screen.getByTestId("runtime-config-json-input"), {
      target: { value: '"15m"' },
    });
    fireEvent.click(screen.getByTestId("runtime-config-submit"));

    expect(await screen.findByTestId("config-diff-row-timeframe")).toHaveTextContent(
      "5m",
    );
    expect(screen.getByTestId("config-diff-row-timeframe")).toHaveTextContent(
      "15m",
    );
    expect(String(fetchMock.mock.calls[0]?.[0])).toContain("/api/hub/v1/bots/bot-123/config/runtime");
    expect(String(fetchMock.mock.calls[1]?.[0])).toContain("/api/hub/v1/bots/bot-123/config/reload");
  });

  it("RuntimeConfigPage_BackendValidationMapsToField", async () => {
    renderPageWithFetch(mockValidationFetch("minimal_roi"));

    selectRuntimeField("minimal_roi");
    fireEvent.change(screen.getByTestId("runtime-config-json-input"), {
      target: { value: '"abc"' },
    });
    fireEvent.click(screen.getByTestId("runtime-config-submit"));

    expect(await screen.findByTestId("field-error-minimal_roi")).toHaveTextContent(
      "minimal_roi",
    );
  });

  it("RuntimeConfigPage_InvalidJSON_DisablesSubmit", async () => {
    renderPageWithFetch(mockSuccessFetch({ diff: [] }));

    fireEvent.change(screen.getByTestId("runtime-config-json-input"), {
      target: { value: '{"broken"' },
    });

    expect(screen.getByTestId("runtime-config-submit")).toBeDisabled();
  });

  it("RuntimeConfigPage_UsesWorkspaceSnapshotForEditorAndSummary", async () => {
    renderPageWithFetch(mockSuccessFetch({ diff: [] }));

    selectRuntimeField("max_open_trades");

    await waitFor(() => expect(screen.getByTestId("runtime-config-json-input")).toHaveValue("1"));
    expect(screen.getByText("ComposeSampleStrategy")).toBeInTheDocument();
    expect(screen.getByText("trade_dry")).toBeInTheDocument();
    expect(screen.getByText("5m")).toBeInTheDocument();
  });
});

function renderPageWithFetch(
  fetchImpl: typeof fetch,
  context: BotWorkspaceContextValue = buildWorkspaceContext(),
) {
  globalThis.fetch = fetchImpl;

  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/bots/bot-123/config"]}>
        <Routes>
          <Route path="/bots/:id" element={<Outlet context={context} />}>
            <Route path="config" element={<RuntimeConfigPage />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function openRuntimeFieldSelect() {
  const select = screen.getByTestId("runtime-config-field-select");
  fireEvent.mouseDown(select.querySelector(".ant-select-selector") ?? select);
}

function selectRuntimeField(field: string) {
  openRuntimeFieldSelect();
  fireEvent.click(screen.getByTitle(field));
}

function buildWorkspaceContext(): BotWorkspaceContextValue {
  return {
    botId: "bot-123",
    bot: {
      id: "bot-123",
      name: "compose-bot",
      mode: "trade_dry",
      state: "online",
      version: "2026.3",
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

function mockSuccessFetch(payload: unknown) {
  return vi.fn(async (_input: RequestInfo | URL) =>
    new Response(JSON.stringify({ data: payload }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

function mockValidationFetch(field: string) {
  return vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        error: {
          code: "VALIDATION_ERROR",
          request_id: "req-1",
          details: { field },
        },
      }),
      { status: 400, headers: { "Content-Type": "application/json" } },
    ),
  );
}
