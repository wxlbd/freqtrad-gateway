import { expect, test } from "@playwright/test";

import { login } from "./helpers";

test("PW_LivePublishRequiresConfirmPhrase", async ({ page }) => {
  await login(page);
  await page.goto("/backtests/task-1");
  await page.getByTestId("publish-live").click();
  await page.getByLabel("确认词").fill("WRONG");
  await page.getByRole("button", { name: "确认发布" }).click();
  await expect(page.getByText("请输入 PUBLISH LIVE")).toBeVisible();
});
