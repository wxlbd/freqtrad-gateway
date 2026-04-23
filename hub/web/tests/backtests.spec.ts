import { expect, test } from "@playwright/test";

import { login } from "./helpers";

test("PW_BacktestDetail_ShowsPublishabilityBadge", async ({ page }) => {
  await login(page);

  await page.goto("/backtests");
  await page.getByTestId("backtest-row-task-1").click();

  await expect(page.getByTestId("publishability-status")).toBeVisible({ timeout: 5_000 });
});
