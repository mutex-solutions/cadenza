import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";

// Layout checks: nothing scrolls the page sideways, Markdown tables are tables, the options template
// stacks its cards at 390, and the sidebar's machine heading stays on one line.

const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

test("a long unbroken word wraps and a Markdown table is a table", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("f3", {
    session: "s1",
    title: "Long words",
    template: "progress",
    data: { summary: `Start ${"x".repeat(400)} end.\n\n| a | b |\n|---|---|\n| 1 | 2 |` },
  });
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 800 });
    await page.goto(`/a/${id}`);
    await expect(page.locator(".cz-body table th").first()).toHaveText("a");
    expect(await sideways(page), `at ${width}`).toBeLessThanOrEqual(0);
  }
});

test("the options template stacks its cards at 390", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("f5", {
    session: "s3",
    title: "Options at 390",
    template: "options",
    data: {
      question: "Which database should the trial use?",
      options: [
        { title: "SQLite", text: "One file next to the binary.", pros: ["Zero setup"], cons: ["Needs a migration path to Postgres"] },
        { title: "Embedded Postgres", text: "Download and run Postgres.", pros: ["Same as production"], cons: ["150 MB download"] },
      ],
    },
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${id}`);
  const card = page.locator(".cz-body .cz-choice").first();
  await expect(card.locator(".cz-cons")).toBeVisible();
  const [box, against] = await Promise.all([card.boundingBox(), card.locator(".cz-cons").boundingBox()]);
  expect(against!.x + against!.width).toBeLessThanOrEqual(box!.x + box!.width + 1);
  expect(await card.evaluate((el) => getComputedStyle(el).display)).toBe("block");
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test("the sidebar's machine heading is one line, without the ## glyph", async ({ app }) => {
  await app.open("a1");
  const heading = app.sidebar.locator(".mach .fold").first();
  await expect(heading).toBeVisible();
  const box = await heading.boundingBox();
  expect(box!.height).toBeLessThan(28);
  expect(await heading.evaluate((el) => getComputedStyle(el, "::before").content)).toBe("none");
});

test("a draft row says it is a draft under its title, on one line", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const { id } = await client.call("draft-save", { body: { title: "Draft for layout", body: "x" } });
  try {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/");
    const row = page.locator(".lib-main .lrow", { hasText: "Draft for layout" }).first();
    await expect(row.locator(".what")).toBeVisible();
    const [title, what] = await Promise.all([row.locator(".ttl").boundingBox(), row.locator(".what").boundingBox()]);
    expect(what!.x).toBe(title!.x);
    expect(what!.height).toBeLessThan(28);
  } finally {
    await client.call("draft-discard", { params: { id } });
  }
});

test("an access request from a project with a long address fits at 390", async ({ cadenza, page }) => {
  const { requests } = await cadenza.owner.client.call("access-requests");
  const asked = requests[0]!;
  await page.route("**/api/v1/sessions", async (route) => {
    const response = await route.fetch();
    const body = (await response.json()) as { sessions: object[] };
    const repo = `https://git.example.com/${"averylongteamname".repeat(4)}/shop.git`;
    await route.fulfill({ response, json: { sessions: body.sessions.map((s) => ({ ...s, repo })) } });
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${asked.artifact_id}`);
  await expect(page.getByText(/averylongteamname/).first()).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test("a pasted link in the search wraps wherever the library repeats it", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await app.gotoLibrary();
  await app.search.fill(`https://cadenza.example.com/a/${"t".repeat(60)}`);
  await expect(app.button("Open this link")).toBeVisible();
  await expect(page.getByText(/^Nothing matches/)).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});
