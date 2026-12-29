import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import type { App } from "../src/app.ts";
import { sessions } from "../src/scenario.ts";

// Normal, Medium and Full: text keeps its line length, everything else takes the room, and your place holds.

const LINE = 623; // the text column of Normal: 41.5rem at the default text size
const prose = "Plain words that go on for long enough to fill the line and more. ".repeat(8);
const wideTable = `| ${"Column | ".repeat(10)}\n| ${"--- | ".repeat(10)}\n| ${"A longer value here | ".repeat(10)}`;
const code = Array.from({ length: 40 }, (_, i) => `const line${i} = "${"x".repeat(180)}";`).join("\n");

/** Posts files as an agent and opens the artifact at Normal. */
async function openFiles(app: App, page: Page, files: Record<string, string | Uint8Array>): Promise<void> {
  const session = sessions.s1;
  const machine = app.agentMachine("s1");
  const paths = [];
  for (const [name, content] of Object.entries(files)) paths.push(await machine.file(session, name, content));
  const { thread } = await machine.json<{ thread: string }>(session, ["post", "--new", "--title", "Widths", ...paths]);
  await page.goto(`/t/${thread}`);
  await page.getByRole("heading", { level: 1 }).waitFor();
}

/** A real picture of the given size. */
async function picture(page: Page, width: number, height: number): Promise<Buffer> {
  await page.setViewportSize({ width, height });
  await page.setContent(`<body style="margin:0;height:100vh;background:linear-gradient(90deg,teal,gold)">`);
  const png = await page.screenshot({ scale: "css" }); // as many pixels as asked for, on every screen
  await page.setViewportSize({ width: 1600, height: 900 });
  return png;
}

const widthOf = (page: Page, selector: string) =>
  page
    .locator(selector)
    .first()
    .evaluate((el) => Math.round(el.getBoundingClientRect().width));
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
const chooser = (page: Page) => page.getByRole("button", { name: /^Width: / });

test.use({ viewport: { width: 1600, height: 900 } });

test("text keeps its line length; tables, code and charts take the room", async ({ app, page }) => {
  const session = sessions.s1;
  const chart = {
    data: {
      values: [
        { day: "Mon", n: 3 },
        { day: "Tue", n: 5 },
      ],
    },
    mark: "bar",
    encoding: { x: { field: "day" }, y: { field: "n", type: "quantitative" } },
  };
  const template = {
    name: "width-check",
    use_for: "Text beside wide blocks.",
    guide: "For the width test.",
    slots: [
      { name: "text", block: "text", label: "Text", required: true },
      { name: "table", block: "table", label: "Table" },
      { name: "code", block: "code", label: "Code" },
      { name: "chart", block: "chart", label: "Chart" },
      { name: "list", block: "list", label: "List" },
    ],
    example: {
      text: `${prose}\n\n${wideTable}`,
      table: { columns: ["A", "B"], rows: [["one", "two"]] },
      code: { language: "ts", code },
      chart,
      list: [prose],
    },
  };
  const machine = app.agentMachine("s1");
  const file = await machine.file(session, "width-check.json", JSON.stringify(template));
  await machine.json(session, ["add-template", file]);
  const { thread } = await machine.json<{ thread: string }>(session, [
    "post",
    "--new",
    "--title",
    "Widths",
    "--template",
    template.name,
    "--data",
    JSON.stringify(template.example),
  ]);
  await page.goto(`/t/${thread}`);
  await page.locator(".cz-slot[data-slot=chart]").scrollIntoViewIfNeeded();
  await page.locator(".cz-chart-canvas svg").waitFor();
  await page.evaluate(() => window.scrollTo(0, 0));

  const seen: Record<string, number[]> = {};
  for (const name of ["Normal", "Medium", "Full"]) {
    await expect(chooser(page)).toHaveText(name);
    const body = await widthOf(page, ".post-body");
    (seen.body ??= []).push(body);
    for (const text of ["h1", ".cz-slot[data-slot=text] p", ".cz-slot[data-slot=list] .cz-list"])
      expect(await widthOf(page, text), `${text} in ${name}`).toBe(LINE);
    for (const wide of [".cz-table-wrap", ".cz-code", ".cz-chart-canvas"])
      expect(await widthOf(page, wide), `${wide} in ${name}`).toBe(body);
    // The chart is drawn again, not only its box.
    await expect.poll(() => widthOf(page, ".cz-chart-canvas svg")).toBeGreaterThan(body - 60);
    (seen.markdownTable ??= []).push(await widthOf(page, ".cz-slot[data-slot=text] .cz-md > :is(table, .cz-md-scroll)"));
    expect(await sideways(page)).toBe(false);
    await page.keyboard.press("Shift+W");
  }
  const [normal, medium, full] = seen.body as [number, number, number];
  expect(normal).toBe(LINE);
  expect(medium).toBeGreaterThan(normal + 200);
  expect(full).toBeGreaterThan(medium + 200);
  expect(seen.markdownTable![2]).toBeGreaterThan(seen.markdownTable![0]!);
});

test("several files: one at a time in Normal, all of them in Medium and Full, and back to the one you read", async ({ app, page }) => {
  const long = (what: string) => `${what}\n${prose}\n`.repeat(12);
  await openFiles(app, page, { "one.log": long("one"), "two.log": long("two"), "three.text": long("three") });
  const files = page.locator(".cz-attachment");
  const counter = page.locator(".cz-counter");
  const onScreen = (i: number) =>
    files.nth(i).evaluate((el) => {
      // The track cuts off the files beside it; the column's padding around it shows none of them.
      const track = el.parentElement!.getBoundingClientRect();
      const r = el.getBoundingClientRect();
      return Math.round(r.left) >= Math.floor(track.left) && r.left < track.right;
    });
  await expect(counter).toHaveText("1 / 3");
  await page.getByRole("button", { name: "Next attachment" }).click();
  await expect(counter).toHaveText("2 / 3");
  await expect.poll(() => onScreen(1)).toBe(true);
  // The smooth scroll has to end before the width changes.
  await expect
    .poll(() => files.nth(1).evaluate((el) => Math.abs(el.getBoundingClientRect().left - el.parentElement!.getBoundingClientRect().left)))
    .toBeLessThan(1);
  const top = () => files.nth(1).evaluate((el) => Math.round(el.getBoundingClientRect().top));
  const before = await top();

  for (const name of ["Medium", "Full"]) {
    await page.keyboard.press("Shift+W");
    await expect(chooser(page)).toHaveText(name);
    await expect(counter).toBeHidden();
    const tops = await files.evaluateAll((all) => all.map((el) => el.getBoundingClientRect().top));
    expect(tops[0]!).toBeLessThan(tops[1]!);
    expect(tops[1]!).toBeLessThan(tops[2]!);
    // A log takes the room, a text file keeps its lines short.
    expect(await widthOf(page, ".cz-log pre")).toBe(await widthOf(page, ".post-body"));
    expect(await widthOf(page, ".cz-text-file:not(.cz-log) pre")).toBe(LINE);
    // The second file is where it was, though the first now stands above it.
    expect(Math.abs((await top()) - before), name).toBeLessThan(60);
    expect(await sideways(page)).toBe(false);
  }

  await files.nth(2).evaluate((el) => window.scrollBy({ top: el.getBoundingClientRect().top - 100, behavior: "instant" }));
  await page.keyboard.press("Shift+W");
  await expect(chooser(page)).toHaveText("Normal");
  await expect(counter).toHaveText("3 / 3");
  await expect.poll(() => onScreen(2)).toBe(true);
  expect(await onScreen(0)).toBe(false);
  expect(await sideways(page)).toBe(false);
});

const log = Array.from({ length: 150 }, (_, i) => `${i} ${"x".repeat(112)}`).join("\n");
const topOf = (page: Page, i: number) =>
  page
    .locator(".cz-attachment")
    .nth(i)
    .evaluate((el) => Math.round(el.getBoundingClientRect().top));
/** The files' text is there, so nothing under them moves any more. */
const drawn = (page: Page, logs: number) => expect(page.locator(".cz-log pre")).toHaveCount(logs);

test("at the top of the page the first of several files and the title stay in view", async ({ app, page }) => {
  await openFiles(app, page, { "one.log": log, "two.log": log, "three.log": log });
  await drawn(page, 1);
  const before = await topOf(page, 0);
  for (const name of ["Medium", "Full"]) {
    await page.keyboard.press("Shift+W");
    await expect(chooser(page)).toHaveText(name);
    await drawn(page, 3);
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
    // Only the bar that turned the files over is gone from above it.
    expect(Math.abs((await topOf(page, 0)) - before), name).toBeLessThan(60);
  }
});

test("a window made wider or narrower keeps the file you were on", async ({ app, page }) => {
  await page.addInitScript(() => localStorage.setItem("cadenza.width", "full"));
  await page.setViewportSize({ width: 800, height: 600 });
  await openFiles(app, page, { "one.log": log, "two.log": log, "three.log": log });
  await page.getByRole("button", { name: "Next attachment" }).click();
  const slid = () =>
    page
      .locator(".cz-attachment")
      .nth(1)
      .evaluate((el) => Math.abs(el.getBoundingClientRect().left - el.parentElement!.getBoundingClientRect().left));
  await expect.poll(slid).toBeLessThan(1);
  await page.evaluate(() => window.scrollTo(0, 250));
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(250);
  const before = await topOf(page, 1);
  for (const width of [1600, 800]) {
    await page.setViewportSize({ width, height: 600 });
    await expect(page.locator(".cz-counter")).toBeVisible({ visible: width === 800 });
    await expect.poll(async () => Math.abs((await topOf(page, 1)) - before), `${width}`).toBeLessThan(60);
  }
  await expect(page.locator(".cz-counter")).toHaveText("2 / 3");
});

test("a log you scrolled keeps the entry you read when its lines wrap anew", async ({ app, page }) => {
  await openFiles(app, page, { "run.log": log });
  const pre = page.locator(".cz-log pre");
  await pre.evaluate((el) => (el.scrollTop = el.scrollHeight / 3));
  const entry = () =>
    pre.evaluate((el) => {
      const { left, top } = el.getBoundingClientRect();
      const at = document.caretRangeFromPoint(left + 20, top + 30)!;
      return el.textContent!.slice(0, at.startOffset).split("\n").length;
    });
  const before = await entry();
  expect(before).toBeGreaterThan(30);
  for (const name of ["Medium", "Full", "Normal"]) {
    await chooser(page).click();
    await expect(chooser(page)).toHaveText(name);
    await expect.poll(async () => Math.abs((await entry()) - before), name).toBeLessThan(3);
  }
});

test("a picture grows to its own size and a pin stays on its spot; a web page fills the width", async ({ app, page }) => {
  const [large, small] = [await picture(page, 1000, 500), await picture(page, 300, 150)];
  await openFiles(app, page, { "large.png": large, "small.png": small, "page.html": "<!doctype html><p>Hello</p>" });
  const image = (i: number) => page.locator(".cz-attachment").nth(i).locator("img");
  // Where a comment at 90% across lands, as a share of the picture. The box around it is what the pin goes by.
  const spot = (i: number) =>
    image(i).evaluate((img) => {
      const box = img.closest(".cz-pick-area")!.getBoundingClientRect();
      const r = img.getBoundingClientRect();
      return Math.round(((box.left + 0.9 * box.width - r.left) / r.width) * 100) / 100;
    });
  await expect.poll(() => image(0).evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(1000);
  const largeSpot = await spot(0);
  await page.getByRole("button", { name: "Next attachment" }).click();
  await expect.poll(() => image(1).evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(300);
  const smallSpot = await spot(1);
  for (const name of ["Medium", "Full"]) {
    await chooser(page).click();
    await expect(chooser(page)).toHaveText(name);
    expect(await spot(0), name).toBeCloseTo(largeSpot, 1);
    expect(await spot(1), name).toBeCloseTo(smallSpot, 1);
    expect(await widthOf(page, ".cz-webpage")).toBe(await widthOf(page, ".post-body"));
  }
  expect(await widthOf(page, ".cz-attachment img")).toBeGreaterThan(990);
});

test("the choice holds after a reload and for the next artifact, and a phone-width window has no button", async ({ app, page }) => {
  await app.open("a1");
  await chooser(page).click();
  await page.reload();
  await expect(chooser(page)).toHaveText("Medium");
  await app.open("u1");
  await expect(chooser(page)).toHaveText("Medium");
  await page.setViewportSize({ width: 412, height: 900 });
  await expect(chooser(page)).toHaveCount(0);
  expect(await sideways(page)).toBe(false);
  // The command bar doesn't offer it either.
  await page.keyboard.press(":");
  await page.getByRole("combobox").fill("copy");
  await expect(page.getByRole("option").first()).toBeVisible();
  await page.getByRole("combobox").fill("change the width");
  await expect(page.getByRole("option")).toHaveCount(0);
});
