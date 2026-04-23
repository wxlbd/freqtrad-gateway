export type ErrorEnvelope = {
  error: {
    code: string;
    message: string;
    request_id?: string;
    details?: unknown;
  };
};

export type SuccessEnvelope<T> = {
  data: T;
};
