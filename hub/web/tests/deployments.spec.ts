import { expect, test } from "@playwright/test";

import { login } from "./helpers";

test("PW_Deployments_TabFilterWorks", async ({ page }) => {
  await login(page);

  await page.goto("/deployments");
  await page.getByTestId("deployments-tab-live").click();

  await expect(page).toHaveURL(/\/deployments\?mode=live$/);
});
