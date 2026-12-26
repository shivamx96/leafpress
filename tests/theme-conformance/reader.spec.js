import { expect, test } from "@playwright/test";

test("starter graph shows its single note without any links", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.goto("/starter/");
  await page.locator(".lp-graph-toggle").click();
  await expect(page.locator(".lp-graph-node")).toBeVisible();
  await expect(page.locator(".lp-graph-link")).toHaveCount(0);
  expect(errors).toEqual([]);
});
