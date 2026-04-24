export type Envelope = {
  type: string;
  bot_id: string;
  event_id: string;
  event_seq: number;
  ts: string;
  data: unknown;
};

type Subscriber = {
  botIds: string[];
  onMsg: (ev: Envelope) => void;
};

type WSHooks = {
  getAccessToken?: () => string | undefined;
};

const wsConfig: Required<WSHooks> = {
  getAccessToken: () => undefined,
};

const jwtSubprotocol = "hub.jwt";

export function configureWSClient(nextHooks: WSHooks): void {
  wsConfig.getAccessToken = nextHooks.getAccessToken ?? (() => undefined);
}

export class WSClient {
  private socket?: WebSocket;
  private subscribers = new Set<Subscriber>();
  private lastSeqByBot: Record<string, number> = {};
  private reconnectDelay = 1_000;
  private reconnectTimer?: number;

  subscribe(botIds: string[], onMsg: (ev: Envelope) => void): () => void {
    const subscriber: Subscriber = { botIds, onMsg };

    this.subscribers.add(subscriber);
    this.ensureConnected();

    return () => {
      this.subscribers.delete(subscriber);

      if (this.subscribers.size === 0) {
        this.clearReconnectTimer();
        this.socket?.close();
        this.socket = undefined;
      }
    };
  }

  private ensureConnected() {
    if (this.socket || this.subscribers.size === 0) {
      return;
    }

    const botIds = Array.from(
      new Set(Array.from(this.subscribers).flatMap((subscriber) => subscriber.botIds)),
    );

    const protocols = this.buildSocketProtocols();
    this.socket = protocols.length === 0
      ? new WebSocket(this.buildSocketURL(botIds))
      : new WebSocket(this.buildSocketURL(botIds), protocols);
    this.socket.onopen = () => {
      this.reconnectDelay = 1_000;
      this.socket?.send(
        JSON.stringify({
          type: "subscribe",
          bot_ids: botIds,
          last_seq: this.lastSeqByBot,
        }),
      );
    };
    this.socket.onmessage = (event) => {
      const envelope = JSON.parse(String(event.data)) as Envelope;
      const currentSeq = this.lastSeqByBot[envelope.bot_id] ?? 0;

      if (envelope.event_seq <= currentSeq) {
        return;
      }

      this.lastSeqByBot[envelope.bot_id] = envelope.event_seq;

      for (const subscriber of this.subscribers) {
        if (subscriber.botIds.includes(envelope.bot_id)) {
          subscriber.onMsg(envelope);
        }
      }
    };
    this.socket.onclose = () => {
      this.socket = undefined;

      if (this.subscribers.size === 0) {
        return;
      }

      this.reconnectTimer = window.setTimeout(() => {
        this.reconnectTimer = undefined;
        this.ensureConnected();
      }, this.reconnectDelay);

      this.reconnectDelay = Math.min(this.reconnectDelay * 2, 30_000);
    };
  }

  private clearReconnectTimer() {
    if (this.reconnectTimer) {
      window.clearTimeout(this.reconnectTimer);
      this.reconnectTimer = undefined;
    }
  }

  private buildSocketURL(botIds: string[]) {
    const url = new URL(`/api/hub/v1/ws?bot_ids=${botIds.join(",")}`, window.location.origin);

    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    return url.toString();
  }

  private buildSocketProtocols() {
    const accessToken = wsConfig.getAccessToken();
    return accessToken ? [jwtSubprotocol, accessToken] : [];
  }
}

export const sharedWSClient = new WSClient();
