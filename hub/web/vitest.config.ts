import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    exclude: ["tests/**/*.spec.ts"],
    include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
    environment: "jsdom",
    globals: true,
  },
});
