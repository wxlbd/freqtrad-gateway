import { fileURLToPath } from "node:url";

import { defineConfig } from "@playwright/test";

const frontendDir = fileURLToPath(new URL(".", import.meta.url));
const hubDir = fileURLToPath(new URL("..", import.meta.url));
const mockAPIBaseURL = process.env.API_BASE_URL || "http://127.0.0.1:18081";

export default defineConfig({
  testDir: "./tests",
  fullyParallel: false,
  retries: process.env.CI ? 2 : 0,
  timeout: 30_000,
  use: {
    baseURL: "http://127.0.0.1:4173",
    trace: "on-first-retry",
  },
  webServer: [
    {
      command: "go run ./web/tests/mock_api_server.go",
      cwd: hubDir,
      env: {
        ...process.env,
        MOCK_HUB_ADDR: "127.0.0.1:18081",
      },
      reuseExistingServer: !process.env.CI,
      url: "http://127.0.0.1:18081/healthz",
    },
    {
      command: "pnpm dev --host 127.0.0.1 --port 4173",
      cwd: frontendDir,
      env: {
        ...process.env,
        API_BASE_URL: mockAPIBaseURL,
      },
      reuseExistingServer: !process.env.CI,
      url: "http://127.0.0.1:4173",
    },
  ],
});
