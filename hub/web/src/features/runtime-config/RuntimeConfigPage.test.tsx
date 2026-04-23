import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { RuntimeConfigPage } from "./RuntimeConfigPage";

describe("RuntimeConfigPage", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("RuntimeConfigPage_InformativePairsIsDisabled", async () => {
    renderPageWithFetch(mockSuccessFetch({ diff: [] }));

    const select = screen.getByTestId("runtime-config-field-select");
    expect(
      (select.querySelector('option[value="informative_pairs"]') as HTMLOptionElement)
        .disabled,
    ).toBe(true);
  });

  it("RuntimeConfigPage_SubmitShowsDiff", async () => {
    const fetchMock = mockSuccessFetch({
      diff: [{ path: "timeframe", before: "5m", after: "15m" }],
      config_ref: "s3://config/demo.json",
    });
    renderPageWithFetch(fetchMock);

    fireEvent.change(screen.getByTestId("runtime-config-field-select"), {
      target: { value: "timeframe" },
    });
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
  });

  it("RuntimeConfigPage_BackendValidationMapsToField", async () => {
    renderPageWithFetch(mockValidationFetch("minimal_roi"));

    fireEvent.change(screen.getByTestId("runtime-config-field-select"), {
      target: { value: "minimal_roi" },
    });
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

    fireEvent.change(screen.getByTestId("runtime-config-field-select"), {
      target: { value: "timeframe" },
    });
    fireEvent.change(screen.getByTestId("runtime-config-json-input"), {
      target: { value: '{"broken"' },
    });

    expect(screen.getByTestId("runtime-config-submit")).toBeDisabled();
  });
});

function renderPageWithFetch(fetchImpl: typeof fetch) {
  globalThis.fetch = fetchImpl;

  return render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={["/bots/bot-123/runtime-config"]}>
        <Routes>
          <Route path="/bots/:id/runtime-config" element={<RuntimeConfigPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockSuccessFetch(payload: unknown) {
  return vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ data: payload }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  ) as typeof fetch;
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
  ) as typeof fetch;
}
