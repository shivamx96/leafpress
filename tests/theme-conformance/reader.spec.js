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

test("search uses the latest query typed before the index loads", async ({ page }) => {
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  await page.route("**/search-index.json", async route => {
    await pending;
    await route.continue();
  });
  await page.goto("/classic-base-base/notes/components/");
  const requested = page.waitForRequest("**/search-index.json");
  await page.locator(".lp-search-toggle").click();
  await requested;
  const input = page.locator(".lp-search-input");
  await input.fill("unmatched");
  await input.fill("callout");
  release();
  await expect(page.locator(".lp-search-result").first()).toContainText(/callout/i);
});

test("search retries a failed index request on reopen", async ({ page }) => {
  await page.route("**/search-index.json", route => route.fulfill({ status: 503 }), { times: 1 });
  await page.goto("/classic-base-base/notes/components/");
  await page.locator(".lp-search-toggle").click();
  await expect(page.locator(".lp-search-results")).toContainText("Reopen search to retry");
  await page.keyboard.press("Escape");
  await page.locator(".lp-search-toggle").click();
  await page.locator(".lp-search-input").fill("callout");
  await expect(page.locator(".lp-search-result").first()).toBeVisible();
});
