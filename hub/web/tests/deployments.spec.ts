import { expect, test } from "@playwright/test";

import { login } from "./helpers";

test("PW_Deployments_TabFilterWorks", async ({ page }) => {
  await login(page);

  await page.goto("/deployments");
  await page.getByTestId("deployments-tab-live").click();

  await expect(page).toHaveURL(/\/deployments\?mode=live$/);
  await page.getByTestId("deployment-row-dep-live-1").click();
  await expect(page.getByTestId("deployment-config-ref")).toHaveText("configs/live.json", { timeout: 5_000 });
  await expect(page.getByTestId("deployment-target-version")).toHaveText("2026.3");
});
