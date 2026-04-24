import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { configureWSClient, WSClient } from "./client";

class FakeWebSocket {
  static instances: FakeWebSocket[] = [];

  url: string;
  protocols: string[];
  sent: string[] = [];
  closed = 0;
  onopen: (() => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onclose: (() => void) | null = null;

  constructor(url: string, protocols?: string | string[]) {
    this.url = url;
    this.protocols = Array.isArray(protocols) ? protocols : protocols ? [protocols] : [];
    FakeWebSocket.instances.push(this);
  }

  send(payload: string) {
    this.sent.push(payload);
  }

  close() {
    this.closed += 1;
    this.onclose?.();
  }

  emitOpen() {
    this.onopen?.();
  }

  emitMessage(payload: unknown) {
    this.onmessage?.({ data: JSON.stringify(payload) } as MessageEvent);
  }
}

describe("WSClient", () => {
  const OriginalWebSocket = globalThis.WebSocket;

  beforeEach(() => {
    FakeWebSocket.instances = [];
    vi.useFakeTimers();
    vi.stubGlobal("WebSocket", FakeWebSocket as unknown as typeof WebSocket);
    configureWSClient({ getAccessToken: () => undefined });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    globalThis.WebSocket = OriginalWebSocket;
  });

  it("WSClient_ReconnectsWithLastSeq", async () => {
    const client = new WSClient();
    const unsubscribe = client.subscribe(["bot-a"], vi.fn());

    const first = FakeWebSocket.instances[0];
    expect(first.url).toBe("ws://localhost:3000/api/hub/v1/ws?bot_ids=bot-a");
    first.emitOpen();
    first.emitMessage({
      type: "entry",
      bot_id: "bot-a",
      event_id: "evt-1",
      event_seq: 1,
      ts: "2026-04-22T00:00:00Z",
      data: {},
    });
    first.close();

    await vi.advanceTimersByTimeAsync(1_000);

    const second = FakeWebSocket.instances[1];
    second.emitOpen();

    expect(second.sent[0]).toBe(
      JSON.stringify({
        type: "subscribe",
        bot_ids: ["bot-a"],
        last_seq: { "bot-a": 1 },
      }),
    );

    unsubscribe();
  });

  it("WSClient_DeduplicatesReplayEvents", () => {
    const onMsg = vi.fn();
    const client = new WSClient();
    client.subscribe(["bot-a"], onMsg);

    const socket = FakeWebSocket.instances[0];
    socket.emitOpen();
    socket.emitMessage({
      type: "entry",
      bot_id: "bot-a",
      event_id: "evt-7a",
      event_seq: 7,
      ts: "2026-04-22T00:00:00Z",
      data: {},
    });
    socket.emitMessage({
      type: "entry",
      bot_id: "bot-a",
      event_id: "evt-7b",
      event_seq: 7,
      ts: "2026-04-22T00:00:01Z",
      data: {},
    });

    expect(onMsg).toHaveBeenCalledTimes(1);
  });

  it("WSClient_ClosesSocketWhenNoSubscribers", () => {
    const client = new WSClient();
    const unsubscribe = client.subscribe(["bot-a"], vi.fn());

    const socket = FakeWebSocket.instances[0];
    socket.emitOpen();
    unsubscribe();

    expect(socket.closed).toBe(1);
  });

  it("WSClient_UsesJWTSubprotocolWhenTokenConfigured", () => {
    configureWSClient({ getAccessToken: () => "jwt-token-123" });

    const client = new WSClient();
    client.subscribe(["bot-a"], vi.fn());

    expect(FakeWebSocket.instances[0]?.protocols).toEqual(["hub.jwt", "jwt-token-123"]);
  });
});
