import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  ApiError,
  apiRequest,
  apiWrite,
  configureApiClient,
} from "./client";

describe("api client", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
    configureApiClient({});
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("client.ts_ParsesBackendError", async () => {
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          error: {
            code: "VALIDATION_ERROR",
            request_id: "abc",
            details: { field: "timeframe" },
          },
        }),
        { status: 422, headers: { "Content-Type": "application/json" } },
      ),
    ) as typeof fetch;

    await expect(apiRequest("/bots")).rejects.toMatchObject({
      status: 422,
      code: "VALIDATION_ERROR",
      requestId: "abc",
      details: { field: "timeframe" },
    });
  });

  it("client.ts_NetworkFailureRaisesNetworkError", async () => {
    globalThis.fetch = vi.fn().mockRejectedValue(new Error("offline")) as typeof fetch;

    await expect(apiRequest("/bots")).rejects.toMatchObject({
      status: 0,
      code: "NETWORK_ERROR",
    });
  });

  it("client.ts_RetriesOnceAfterRefresh", async () => {
    let accessToken = "expired-token";
    let secondAttemptAuthorization: string | null = null;
    const refreshTokens = vi.fn().mockImplementation(async () => {
      accessToken = "fresh-token";
      return true;
    });

    configureApiClient({
      getAccessToken: () => accessToken,
      refreshTokens,
    });

    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({ error: { code: "UNAUTHENTICATED" } }),
          { status: 401, headers: { "Content-Type": "application/json" } },
        ),
      )
      .mockImplementationOnce(async (input: RequestInfo | URL, init?: RequestInit) => {
        secondAttemptAuthorization = new Headers(init?.headers).get(
          "Authorization",
        );

        return new Response(JSON.stringify({ data: { ok: true } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      });

    globalThis.fetch = fetchMock as typeof fetch;

    const response = await apiRequest<{ ok: boolean }>("/bots");

    expect(response.ok).toBe(true);
    expect(refreshTokens).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(secondAttemptAuthorization).toBe("Bearer fresh-token");
  });

  it("client.ts_SkipAuthRefreshPreventsRecursiveRefresh", async () => {
    const refreshTokens = vi.fn().mockResolvedValue(true);
    configureApiClient({ refreshTokens });
    globalThis.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: { code: "UNAUTHENTICATED" } }), {
        status: 401,
        headers: { "Content-Type": "application/json" },
      }),
    ) as typeof fetch;

    await expect(
      apiRequest("/auth/refresh", { method: "POST", skipAuthRefresh: true }),
    ).rejects.toMatchObject({
      status: 401,
      code: "UNAUTHENTICATED",
    });
    expect(refreshTokens).not.toHaveBeenCalled();
  });

  it("client.ts_UsesApiErrorInstance", async () => {
    globalThis.fetch = vi.fn().mockRejectedValue(new Error("offline")) as typeof fetch;

    try {
      await apiRequest("/bots");
    } catch (error) {
      expect(error).toBeInstanceOf(ApiError);
    }
  });

  it("client.ts_ApiWriteAddsIdempotencyKey", async () => {
    vi.stubGlobal("crypto", { randomUUID: () => "idem-1" });
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ data: { ok: true } }), { status: 200 }),
    );
    vi.stubGlobal("fetch", fetchMock);

    await apiWrite<{ ok: boolean }>("/bots/bot-1/actions/start", {
      method: "POST",
    });

    const headers = fetchMock.mock.calls[0]?.[1]?.headers as Headers;
    expect(headers.get("Idempotency-Key")).toBe("idem-1");
  });

  it("client.ts_Empty204ReturnsUndefined", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response(null, { status: 204 })),
    );

    await expect(
      apiWrite<void>("/bots/bot-1/actions/start", { method: "POST" }),
    ).resolves.toBeUndefined();
  });
});
