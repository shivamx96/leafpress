import { expect, test } from "@playwright/test";

async function openGraph(page, theme) {
  // Two disjoint edges let us detect a stale highlight when selection moves.
  await page.route("**/graph.json", route => route.fulfill({ json: {
    nodes: ["one", "two", "three", "four"].map(id => ({ id, title: id, url: "/" + id + "/" })),
    edges: [{ source: "one", target: "two" }, { source: "three", target: "four" }]
  } }));
  await page.goto(`/${theme}-base-base/notes/components/`);
  await page.locator(".lp-graph-toggle").click();
  await expect(page.locator(".lp-graph-link")).toHaveCount(2);
}

async function accentColor(page) {
  return page.evaluate(() => {
    const probe = document.createElement("span");
    probe.style.color = "var(--lp-accent)";
    document.body.appendChild(probe);
    const color = getComputedStyle(probe).color;
    probe.remove();
    return color;
  });
}

for (const theme of ["classic", "aurora", "paper", "quiet", "terminal"]) {
  test(`${theme} highlights only connected graph edges across theme changes`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await openGraph(page, theme);
    const nodes = page.locator(".lp-graph-node");
    const first = page.locator(".lp-graph-link").first();
    const second = page.locator(".lp-graph-link").last();
    const idle = await first.evaluate(el => getComputedStyle(el).stroke);

    await nodes.first().dispatchEvent("mouseenter");
    await expect(first).toHaveCSS("stroke", await accentColor(page));
    await expect(first).toHaveCSS("stroke-width", "2.5px");
    await expect(second).toHaveCSS("stroke", idle);
    await nodes.first().dispatchEvent("mouseleave");
    await expect(first).toHaveCSS("stroke", idle);
    await expect(first).toHaveCSS("stroke-width", "1.5px");

    await nodes.first().dispatchEvent("click");
    await page.emulateMedia({ colorScheme: "dark" });
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await expect(first).toHaveCSS("stroke", await accentColor(page));
    await expect(second).not.toHaveCSS("stroke", await accentColor(page));
    await nodes.last().dispatchEvent("click");
    await expect(second).toHaveCSS("stroke", await accentColor(page));
    await expect(first).toHaveCSS("stroke-width", "1.5px");
    await page.locator(".lp-graph-panel-body svg").dispatchEvent("click");
    await expect(second).toHaveCSS("stroke-width", "1.5px");
    await expect(second).toHaveCSS("stroke", await first.evaluate(el => getComputedStyle(el).stroke));
  });
}

test("graph nodes share a tab stop and support selection and navigation", async ({ page }) => {
  await openGraph(page, "classic");
  const nodes = page.getByRole("toolbar", { name: "Graph nodes" }).getByRole("button");
  const first = nodes.first();
  const last = nodes.last();
  const graph = page.locator(".lp-graph-panel-body");
  const height = await graph.evaluate(el => el.clientHeight);
  await page.keyboard.press("Tab");
  await expect(first).toBeFocused();
  await expect(first).toHaveAccessibleName("one");
  await expect(page.locator(".lp-graph-help")).toBeVisible();
  expect(await graph.evaluate(el => el.clientHeight)).toBe(height);
  await expect(page.locator(".lp-graph-link").first()).toHaveCSS("stroke-width", "2.5px");

  await page.keyboard.press("Space");
  await expect(first).toHaveAttribute("aria-pressed", "true");
  await page.keyboard.press("ArrowLeft");
  await expect(last).toBeFocused();
  await expect(first).toHaveAttribute("aria-pressed", "false");
  await page.keyboard.press("ArrowDown");
  await expect(first).toBeFocused();
  await page.keyboard.press("End");
  await expect(last).toBeFocused();
  await page.keyboard.press("Home");
  await expect(first).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(last).toBeFocused();
  await expect(page.locator('.lp-graph-node[tabindex="0"]')).toHaveCount(1);
  await page.keyboard.press("Tab");
  await expect(page.locator(".lp-graph-close")).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(last).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(last).toHaveAttribute("aria-pressed", "true");
  await page.route("**/four/", route => route.fulfill({ body: "Fourth note" }));
  await page.keyboard.press("Space");
  await expect(page).toHaveURL(/\/four\/$/);
});

test("only the authored home page marks the home node as current", async ({ page }) => {
  for (const path of ["/", "/404.html", "/journal/", "/tags/"]) {
    await page.goto("/classic-base-base" + path);
    await page.locator(".lp-graph-toggle").click();
    await expect(page.locator(".lp-graph-node").first()).toBeVisible();
    const current = path === "/" ? 1 : 0;
    await expect(page.locator(".lp-graph-node--current")).toHaveCount(current);
    await expect(page.locator('.lp-graph-node[aria-current="page"]')).toHaveCount(current);
    await expect(page.locator('.lp-graph-node[tabindex="0"]')).toHaveCount(1);
  }
});

test("reopening during graph loading keeps one set of node controls", async ({ page }) => {
  await page.goto("/classic-base-base/notes/components/");
  const requests = [];
  page.on("request", request => {
    if (request.url().endsWith("/graph.json")) requests.push(request);
  });
  // Reopen in the same task, before even a cached response can resolve.
  await page.evaluate(() => {
    const toggle = document.querySelector(".lp-graph-toggle");
    toggle.click();
    document.querySelector(".lp-graph-close").click();
    toggle.click();
  });
  await expect(page.getByRole("toolbar", { name: "Graph nodes" })).toHaveCount(1);
  await expect(page.locator('.lp-graph-node[tabindex="0"]')).toHaveCount(1);
  expect(requests).toHaveLength(1);
});

test("growth descriptions appear on the article marker and focused list links", async ({ page }) => {
  const base = "/classic-base-base";
  const description = "Evergreen: Fully grown and refined";
  const tooltip = marker => marker.evaluate(el => getComputedStyle(el, "::after").visibility);
  await page.goto(base + "/notes/components/");
  await page.keyboard.press("Tab");
  const growth = page.locator(".lp-growth");
  await expect(growth).toHaveAccessibleName(description);
  await growth.focus();
  await expect(growth).toBeFocused();
  await expect(growth).toHaveCSS("outline-style", "solid");
  await expect.poll(() => tooltip(growth)).toBe("visible");
  await page.keyboard.press("Tab");
  await expect.poll(() => tooltip(growth)).toBe("hidden");

  for (const listing of ["/notes/", "/tags/systems/"]) {
    await page.goto(base + listing);
    await page.keyboard.press("Tab");
    const link = page.locator(".lp-index-link", { hasText: "Component Gallery" });
    const icon = link.locator(".lp-index-growth");
    await expect(icon).toHaveAccessibleName(description);
    await link.focus();
    await expect.poll(() => tooltip(icon)).toBe("visible");
    await expect(icon).not.toHaveAttribute("tabindex");
    await page.keyboard.press("Tab");
    await expect.poll(() => tooltip(icon)).toBe("hidden");
  }
});
