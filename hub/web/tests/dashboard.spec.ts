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
  await expect(page.getByTestId("bot-status")).toHaveText(/\S+/, { timeout: 5_000 });
});
