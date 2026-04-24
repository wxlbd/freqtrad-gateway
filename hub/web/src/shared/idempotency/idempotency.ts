export function newIdempotencyKey(scope: string): string {
  const random = globalThis.crypto?.randomUUID?.();

  if (random) {
    return random;
  }

  return `${scope}-${Date.now()}`;
}
