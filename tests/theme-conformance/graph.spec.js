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
