import { expect, test } from "@playwright/test";

import { login } from "./helpers";

test("PW_DashboardShowsAtLeastOneBot", async ({ page }) => {
  await login(page);

  await expect(page.getByTestId("bot-row-bot-1")).toBeVisible({ timeout: 5_000 });
});

test("PW_BotDetail_WS_ReceivesWithin5s", async ({ page }) => {
  await login(page);

  const wsPromise = page.waitForEvent("websocket", {
    predicate: (socket) => socket.url().includes("/api/hub/v1/ws"),
    timeout: 5_000,
  });

  await page.goto("/bots/bot-1");

  const socket = await wsPromise;
  expect(socket.url()).toContain("/api/hub/v1/ws");
  await expect(page.getByTestId("bot-runtime-state")).toContainText("running", { timeout: 5_000 });
});

test("PW_DataCenter_ShowsSnapshotAndTraceDetails", async ({ page }) => {
  await login(page);

  await page.goto("/data");
  await page.getByTestId("data-snapshot-row-ds-1").click();
  await expect(page.getByTestId("data-snapshot-id")).toHaveText("ds-1", { timeout: 5_000 });

  await page.goto("/data/pairlists/ps-1");
  await expect(page.getByTestId("pairlist-pair-count")).toHaveText("2", { timeout: 5_000 });

  await page.goto("/data/launch-manifests/manifest-1");
  await expect(page.getByTestId("launch-manifest-target-version")).toHaveText("2026.3", { timeout: 5_000 });
});

test("PW_FreqAI_ShowsFeatureColumns", async ({ page }) => {
  await login(page);

  await page.goto("/bots/bot-1/freqai");
  await page.getByRole("tab", { name: "特征" }).click();

  await expect(page.getByTestId("freqai-feature-column-0")).toHaveText("%-rsi", { timeout: 5_000 });
});
