import type { ErrorEnvelope, SuccessEnvelope } from "./types";
import { newIdempotencyKey } from "../../shared/idempotency/idempotency";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    public requestId?: string,
    public details?: unknown,
  ) {
    super(code);
  }
}

type AuthHooks = {
  getAccessToken?: () => string | undefined;
  refreshTokens?: () => Promise<boolean>;
  onUnauthorized?: () => void;
};

type ApiRequestInit = RequestInit & {
  skipAuthRefresh?: boolean;
};

const apiConfig: Required<AuthHooks> = {
  getAccessToken: () => undefined,
  refreshTokens: async () => false,
  onUnauthorized: () => undefined,
};

export function configureApiClient(nextHooks: AuthHooks): void {
  apiConfig.getAccessToken = nextHooks.getAccessToken ?? (() => undefined);
  apiConfig.refreshTokens = nextHooks.refreshTokens ?? (async () => false);
  apiConfig.onUnauthorized = nextHooks.onUnauthorized ?? (() => undefined);
}

export async function apiRequest<T>(path: string, init: ApiRequestInit = {}): Promise<T> {
  try {
    return await requestWithRetry<T>(path, init);
  } catch (error) {
    if (error instanceof ApiError) {
      throw error;
    }

    throw new ApiError(0, "NETWORK_ERROR");
  }
}

export async function apiWrite<T>(path: string, init: RequestInit): Promise<T> {
  const headers = new Headers(init.headers);

  if (!headers.has("Idempotency-Key")) {
    headers.set("Idempotency-Key", newIdempotencyKey(path));
  }

  return apiRequest<T>(path, { ...init, headers });
}

async function requestWithRetry<T>(
  path: string,
  init: ApiRequestInit,
  hasRetried = false,
): Promise<T> {
  const { skipAuthRefresh, ...requestInit } = init;
  const response = await fetch(`/api/hub/v1${path}`, {
    ...requestInit,
    headers: buildHeaders(requestInit.headers),
  });

  if (response.status === 401 && !hasRetried && !skipAuthRefresh) {
    const refreshed = await apiConfig.refreshTokens();

    if (refreshed) {
      return requestWithRetry<T>(path, init, true);
    }

    apiConfig.onUnauthorized();
  }

  if (!response.ok) {
    throw await parseError(response);
  }

  if (response.status === 204) {
    return undefined as T;
  }

  const body = (await response.json()) as SuccessEnvelope<T>;

  return body.data;
}

function buildHeaders(headers?: HeadersInit): Headers {
  const nextHeaders = new Headers(headers);
  const accessToken = apiConfig.getAccessToken();

  if (accessToken) {
    nextHeaders.set("Authorization", `Bearer ${accessToken}`);
  }

  return nextHeaders;
}

async function parseError(response: Response): Promise<ApiError> {
  const body = (await response.json()) as ErrorEnvelope;

  return new ApiError(
    response.status,
    body.error.code,
    body.error.request_id,
    body.error.details,
  );
}
