import type { VitestUtils } from "vitest";

export function createMatchMedia() {
  return (query: string): MediaQueryList => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  });
}

export function stubBrowserLayout(vi: VitestUtils) {
  vi.stubGlobal("matchMedia", createMatchMedia());
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  vi.stubGlobal(
    "getComputedStyle",
    () =>
      ({
        getPropertyValue: () => "",
        height: "0px",
        width: "0px",
      }) as unknown as CSSStyleDeclaration,
  );
}
