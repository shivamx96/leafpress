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

test("search cycles focus through live results and restores the shortcut source", async ({ page }) => {
  await page.goto("/classic-base-base/notes/components/");
  const source = page.locator("#lists-and-tasks .lp-heading-anchor");
  await source.focus();
  await page.keyboard.press("Control+k");
  const dialog = page.getByRole("dialog", { name: "Search" });
  const input = dialog.getByRole("textbox", { name: "Search pages" });
  await expect(dialog).toHaveAttribute("aria-modal", "true");
  await expect(input).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  await expect(input).toBeFocused();
  await input.fill("note");
  const links = dialog.getByRole("link");
  await expect(links.first()).toBeVisible();
  await page.keyboard.press("Shift+Tab");
  await expect(links.last()).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(input).toBeFocused();
  // A click on non-interactive content can leave no active control.
  await input.evaluate(el => el.blur());
  await page.keyboard.press("Shift+Tab");
  await expect(links.last()).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(input).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(links.first()).toBeFocused();
  await page.keyboard.press("Control+k");
  await expect(source).toBeFocused();
  await expect(dialog).toBeHidden();
});

test("search restores focus to the Everything summary when its menu closes", async ({ page }) => {
  await page.goto("/classic-everything/notes/components/");
  const picker = page.locator(".lp-section-picker");
  const summary = picker.locator("summary");
  await summary.click();
  const source = picker.getByRole("link").first();
  await source.focus();
  await expect(source).toBeFocused();
  await page.keyboard.press("Control+k");
  await expect(page.locator(".lp-search-input")).toBeFocused();
  await expect(picker).not.toHaveAttribute("open");
  await page.keyboard.press("Escape");
  await expect(summary).toBeFocused();
});

test("mobile dialogs keep focus and return to a visible navigation control", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/classic-base-base/notes/components/");
  const search = page.locator(".lp-search-toggle");
  await search.click();
  const close = page.locator(".lp-search-close");
  await page.keyboard.press("Tab");
  await expect(close).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(page.locator(".lp-search-input")).toBeFocused();
  await close.click();
  await expect(search).toBeFocused();

  const menu = page.locator(".lp-nav-menu-toggle");
  await menu.click();
  await page.locator(".lp-graph-toggle").click();
  await expect(page.locator(".lp-graph-close")).toBeFocused();
  await page.keyboard.press("Control+k");
  await expect(page.getByRole("dialog")).toHaveCount(1);
  await expect(page.locator(".lp-graph-close")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(menu).toBeFocused();
});

test("Copy works for highlighted, plain and unknown code without copying controls", async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText: async value => { window.copiedCode = value; } }
    });
  });
  await page.goto("/classic-base-base/notes/components/");
  for (const snippet of ["type Theme struct", "base -> selected theme", "a < b && b > c"]) {
    const pre = page.locator(".lp-content pre").filter({ hasText: snippet });
    const original = await pre.locator("code").textContent();
    const copy = pre.getByRole("button", { name: "Copy code to clipboard" });
    await expect(copy).toHaveCount(1);
    await copy.focus();
    await copy.press("Enter");
    await expect(copy).toHaveText("Copied!");
    expect(await page.evaluate(() => window.copiedCode)).toBe(original);
  }
  await expect(page.locator(".mermaid .lp-copy-button")).toHaveCount(0);
});

test("authored sections have previews, backlinks and a current graph node", async ({ page }) => {
  const base = "/classic-base-base";
  await page.goto(base + "/notes/connections/");
  const link = page.locator('.lp-wikilink', { hasText: "field notes" });
  await link.hover();
  await expect(page.locator(".lp-link-preview-title")).toHaveText("Field Notes");
  await expect(page.locator(".lp-link-preview-content")).toContainText("custom introduction");
  await link.click();
  await expect(page.locator(".lp-backlink", { hasText: "Connected Notes" })).toHaveAttribute("href", base + "/notes/connections/");
  await page.locator(".lp-graph-toggle").click();
  await expect(page.locator(".lp-graph-node--current")).toHaveCount(1);
  await expect(page.locator(".lp-graph-panel")).toHaveAttribute("data-current-slug", "notes");
});

test("heading wiki-links navigate locally and preview the destination page", async ({ page }) => {
  const base = "/classic-base-base";
  await page.goto(base + "/notes/connections/");
  const local = page.locator(".lp-wikilink", { hasText: "jump to backlinks" });
  await expect(local).toHaveAttribute("href", "#links-backlinks");
  await local.click();
  await expect(page).toHaveURL(/\/notes\/connections\/#links-backlinks$/);
  await expect(page.locator("#links-backlinks")).toBeInViewport();

  const cross = page.locator(".lp-wikilink", { hasText: "the task list" });
  await expect(cross).toHaveAttribute("href", base + "/notes/components/#lists-and-tasks");
  await cross.hover();
  await expect(page.locator(".lp-link-preview-title")).toHaveText("Component Gallery");
  await cross.click();
  await expect(page).toHaveURL(/\/notes\/components\/#lists-and-tasks$/);
  await expect(page.locator("#lists-and-tasks")).toBeInViewport();
});
