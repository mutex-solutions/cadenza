import { expect, guideCase } from "../src/fixtures.ts";

// Test guide group "Library".

guideCase("lib-land", "Landing on the web", ["library"], async ({ app }) => {
  await app.gotoLibrary();
  await expect(app.heading(/^Library/)).toBeVisible();
  await expect(app.search).toBeVisible();
  await expect(app.filter).toBeVisible();
  await expect(app.heading("Needs you")).toBeVisible();
  await expect(app.heading("Today")).toBeVisible();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
});

guideCase("lib-filter", "Filters and the result line", ["library"], async ({ app, page }) => {
  await app.gotoLibrary();
  await app.chip(/^Needs you/).click();
  await app.pickFilter("vm0");
  await page.keyboard.press("Escape");
  await expect(app.resultLine).toContainText("Needs you");
  await expect(app.resultLine).toContainText("vm0");
  await expect(app.row(/Pick a job queue/)).toBeHidden();
  await app.resultLine.getByRole("button", { name: "Clear" }).click();
  await expect(app.resultLine).toBeHidden();
  await expect(app.search).toBeFocused();
});

guideCase("lib-chips", "Public, Agents can read, Approved", ["library", "sharing"], async ({ app, page }) => {
  await app.gotoLibrary();
  for (const option of ["Public", "Agents can read", "Approved"]) {
    await app.pickFilter(option);
    await page.keyboard.press("Escape");
    await expect(app.resultLine).toContainText(option);
    await app.resultLine.getByRole("button", { name: "Clear" }).click();
  }
});

guideCase("lib-one-agent", "One agent, and Only you", ["library", "sharing"], async ({ app, page, cadenza }) => {
  const body = { rule: "owner", hidden: true };
  await cadenza.owner.client.call("artifact-access-set", { params: { id: cadenza.seed.own.u2! }, body });
  await app.gotoLibrary();
  await app.pickFilter("Codex, agent");
  await expect(app.resultLine).toContainText("Codex");
  await expect(app.row(/Pick a job queue/)).toBeVisible();
  await expect(app.row(/Checkout redesign/)).toBeHidden();
  // What others can open and what only you can never stand together: the last choice wins, and it is said.
  await app.pickFilter(/^Public/);
  await app.pickFilter(/^Only you/);
  await expect(page.getByText("Public is off.")).toBeAttached();
  await expect(app.menu.getByRole("menuitemradio", { name: "Codex, agent" })).toHaveAttribute("aria-checked", "true");
  await app.pickFilter("Yours");
  await page.keyboard.press("Escape");
  await expect(app.resultLine).toContainText("Yours");
  await expect(app.resultLine).toContainText("Only you");
  // The one row found has the sign that says so.
  await expect(page.locator(".lib-list .see")).toHaveCount(1);
  await expect(page.locator(".lib-list .see")).toHaveAttribute("title", "Who can see it: you");
  await expect(app.row(/refunds-q4/)).toBeVisible();
  await app.resultLine.getByRole("button", { name: "Clear" }).click();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
});

guideCase("lib-search", "Search", ["library"], async ({ app }) => {
  await app.gotoLibrary();
  await app.search.fill("check");
  await expect(app.resultLine).toContainText(/\d+ of \d+ match “check”/);
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  await expect(app.row(/Pick a job queue/)).toBeHidden();
  await app.search.fill("codex");
  await expect(app.row(/Pick a job queue/)).toBeVisible();
  await app.search.fill("verdict");
  await expect(app.row(/Checkout tests/)).toBeVisible();
});

guideCase("lib-groupby", "Group by and From agents", ["library"], async ({ app, page }) => {
  await app.gotoLibrary();
  await app.groupBy.click();
  await app.menu.getByRole("menuitemradio", { name: "Author" }).click();
  await expect(app.heading("From agents")).toBeVisible();
  await app.groupBy.click();
  await app.menu.getByRole("menuitemradio", { name: "Date" }).click();
  await expect(app.heading("vm0")).toBeHidden();
  await app.pickFilter("From agents");
  await page.keyboard.press("Escape");
  await expect(app.resultLine).toContainText("From agents");
  await page.reload();
  await expect(app.groupBy).toHaveAccessibleName(/Date/);
  await app.groupBy.click();
  await app.menu.getByRole("menuitemradio", { name: "Client" }).click();
  // Your uploads sit under the browser they came from, agents' work under their CLI.
  await expect(app.heading("Chrome on macOS")).toBeVisible();
  await expect(app.heading("vm0")).toBeVisible();
});

guideCase("lib-order", "Groups stay in place", ["library"], async ({ app, page }) => {
  await app.groupedBy("client");
  await app.gotoLibrary();
  // What arrives before the library is there shows at once, with no button.
  await expect(app.row(/Checkout tests/).first()).toBeVisible();
  const groups = page.getByRole("heading", { level: 3 });
  const before = await groups.allTextContents();
  await app.arrive("lib-order", { session: "s3", title: "Retry queue load test", template: "test-report" });
  await app.showNew();
  await expect(app.row(/Retry queue load test/)).toBeVisible({ timeout: 15_000 });
  expect(await groups.allTextContents()).toEqual(before);
  const macbook = page.getByRole("region", { name: /macbook/ });
  await expect(macbook.getByRole("link").first()).toContainText("Retry queue load test");
});

guideCase("lib-star", "Star and fold", ["library", "artifact"], async ({ app, page }) => {
  await app.groupedBy("client");
  await app.open("a1");
  await app.moreMenu("Star");
  await expect(app.sidebar.getByRole("heading", { name: /Starred/ })).toBeVisible();
  await app.undo();
  await expect(app.sidebar.getByRole("heading", { name: /Starred/ })).toBeHidden();
  await app.sidebar.getByRole("button", { name: /vm0/ }).click();
  await page.reload();
  // The open artifact keeps its row; the rest of the folded group is away.
  await expect(app.row(/Checkout redesign/, app.sidebar)).toBeVisible();
  await expect(app.row(/Checkout tests/, app.sidebar)).toBeHidden();
  await app.sidebar.getByRole("button", { name: /vm0/ }).click();
  await expect(app.row(/Checkout tests/, app.sidebar)).toBeVisible();
});

guideCase("lib-rowmenu", "A menu on each row", ["library"], async ({ app, page }) => {
  await app.open("a1");
  await app.rowMenu(/Checkout tests/, "Star");
  await expect(app.toast(/Starred/)).toBeVisible();
  await app.undo();
  await app.row(/Checkout tests/, app.sidebar).click({ button: "right" });
  await expect(app.menu.getByRole("menuitem", { name: "Copy id for agents" })).toBeVisible();
  await expect(app.menu.getByRole("menuitem", { name: "Delete" })).toBeHidden();
  await page.keyboard.press("Escape");
  await app.row(/Checkout tests/, app.sidebar).focus();
  await page.keyboard.press(".");
  await expect(app.menu).toBeVisible();
});

guideCase("lib-arrive", "A new artifact arrives", ["library"], async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  const shown = () => page.locator(".lib-main [data-row]").evaluateAll((rows) => rows.map((r) => r.getAttribute("data-row")));
  const before = await shown();
  await page.mouse.wheel(0, 2000);
  await app.arrive("lib-arrive", { session: "extra", title: "Promo field A/B test", template: "experiment" });
  await expect(app.newArtifacts).toContainText(/^\d+ new.* · Show$/, { timeout: 15_000 });
  // Nothing moves until you ask.
  expect(await shown()).toEqual(before);
  await app.newArtifacts.click();
  await expect(app.row(/Promo field A\/B test/)).toBeInViewport();
  await expect(app.newArtifacts).toBeHidden();
});

guideCase("lib-rows", "Rows read cleanly", ["library"], async ({ app, page }) => {
  for (const width of [412, 884, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    await app.gotoLibrary();
    for (const name of await page.getByRole("link").allTextContents()) {
      expect(name.trim()).not.toMatch(/·$/);
      expect(name).not.toMatch(/^\s*[A-Z]\s/);
    }
  }
});
