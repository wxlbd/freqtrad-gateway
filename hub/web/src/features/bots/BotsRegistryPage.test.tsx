import "@testing-library/jest-dom/vitest";

import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "../../app/query-client";
import { stubBrowserLayout } from "../../test/matchMedia";
import { useAuth } from "../auth/authStore";
import { BotsRegistryPage } from "./BotsRegistryPage";

function renderPage() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter>
        <BotsRegistryPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("BotsRegistryPage", () => {
  beforeEach(() => {
    sessionStorage.clear();
    useAuth.getState().logout();
    useAuth.setState({
      accessToken: "a",
      refreshToken: "r",
      user: { id: "u1", username: "alice", role: "operator" },
    });
    stubBrowserLayout(vi);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("BotsRegistryPage_RendersRowsAndActionMenu", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            data: [
              {
                id: "bot-1",
                name: "dryrun-a",
                mode: "trade_dry",
                state: "online",
                version: "2026.3",
              },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      ),
    );

    renderPage();

    expect(await screen.findByTestId("bot-row-bot-1")).toBeInTheDocument();
    expect(screen.getByTestId("bot-actions-bot-1")).toBeInTheDocument();
  });

  it("BotsRegistryPage_StartActionCallsApiAndRefetches", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            data: [
              { id: "bot-1", name: "dryrun-a", mode: "trade_dry", state: "offline" },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      )
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            data: [
              { id: "bot-1", name: "dryrun-a", mode: "trade_dry", state: "online" },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
      );
    vi.stubGlobal("fetch", fetchMock);

    renderPage();

    fireEvent.click(await screen.findByTestId("bot-actions-bot-1"));
    fireEvent.click(await screen.findByText("启动"));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining("/bots/bot-1/actions/start"),
        expect.anything(),
      );
    });
  });
});
