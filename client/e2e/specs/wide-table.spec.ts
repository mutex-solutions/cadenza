// Exercise native table scrolling with a temporary button that starts Tab immediately before the scroll box.
import AxeBuilder from "@axe-core/playwright";
import { uploadFiles } from "@cadenza/app-transport";
import type { Locator, Page } from "@playwright/test";
import { jsCall, type HostPost } from "../../apps/mobile/src/lib/bridge.ts";
import { buildHostHtml } from "../../apps/mobile/src/lib/hostHtml.ts";
import { makeCanvas } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

const columns = Array.from({ length: 8 }, (_, i) => `Column ${i + 1}`);
const row = columns.map((column) => `${column} value`);
const markdownTable = [columns, columns.map(() => "---"), row].map((cells) => `| ${cells.join(" | ")} |`).join("\n");
const wideMarkdown = [`${columns.join(" | ")} | ${columns.join(" | ")}`, Array(16).fill("---").join(" | "), [...row, ...row].join(" | ")]
  .map((line) => `| ${line} |`)
  .join("\n");

test.use({ viewport: { width: 390, height: 844 } });

async function expectKeyboardScroll(page: Page, table: Locator, name: string) {
  await expect(table).toBeVisible();
  const { violations } = await new AxeBuilder({ page })
    .include(".cz-table-wrap, .cz-md, .post-summary, .summary, .cz-host-summary, .cz-ask-q, .cz-asked")
    .withRules(["scrollable-region-focusable"])
    .analyze();
  expect.soft(violations.flatMap((v) => v.nodes.map((n) => `${v.id}: ${n.target.join(" ")}`))).toEqual([]);

  const box = page.getByRole("group", { name, exact: true }).and(table.locator(".."));
  await expect(box).toHaveAttribute("tabindex", "0");
  // Start just before the table in the tab order without depending on the surrounding toolbar.
  await box.evaluate((el) => {
    const before = document.createElement("button");
    before.setAttribute("data-table-tab-start", "");
    el.before(before);
    before.focus();
  });
  await page.keyboard.press("Tab");
  await expect(box).toBeFocused();
  await page.locator("[data-table-tab-start]").evaluate((el) => el.remove());
  await expect(box).toHaveCSS("outline-style", "solid");
  await expect(box).toHaveCSS("outline-width", "2px");
  await expect(async () => {
    await page.keyboard.press("ArrowRight");
    expect(await box.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0);
  }).toPass({ timeout: 5000 });
}

test("a wide template table can be read with the keyboard", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("wide-table", {
    session: "extra",
    title: "Wide failures",
    template: "test-report",
    data: { verdict: { tone: "danger", text: "1 failed" }, counts: [{ label: "Failed", value: 1 }], failures: { columns, rows: [row] } },
  });
  await page.goto(`/a/${id}`);
  await expectKeyboardScroll(page, page.locator(".cz-table"), "Failures");
  const box = page.locator(".cz-table-wrap");
  await expect(box).toHaveAttribute("role", "group");
  await page.setViewportSize({ width: 1700, height: 844 });
  await expect.poll(() => box.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  await expect(box).not.toHaveAttribute("tabindex", "0");
  await expect(box).not.toHaveAttribute("role", /./);
  await expect(box).not.toHaveAttribute("aria-label", /./);
  await expect(box).toBeFocused();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(box).toHaveAttribute("tabindex", "0");
});

test("a wide Markdown table inside a template post can be read with the keyboard", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("wide-template-markdown", {
    session: "extra",
    title: "Wide summary",
    template: "progress",
    data: { summary: markdownTable },
  });
  await page.goto(`/a/${id}`);
  await expectKeyboardScroll(page, page.locator(".cz-md table"), "Summary, table 1");
  const box = page.locator(".cz-md-scroll");
  await expect(box).toHaveCSS("margin-top", "0px");
  await expect(box).toHaveCSS("margin-bottom", "0px");
});

test("a wide Markdown table in a canvas can be read with the keyboard", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const body = markdownTable.replace("Column 1 value", "[Read the result](https://example.test/result)");
  const id = await makeCanvas(client, "Wide canvas", body);
  await page.goto(`/a/${id}`);
  await expectKeyboardScroll(page, page.locator(".post-summary table"), "Wide canvas, table 1");

  const link = page.getByRole("link", { name: "Read the result" });
  await link.evaluate((el) => {
    el.addEventListener("click", (event) => {
      event.preventDefault();
      el.setAttribute("data-activated", "true");
    });
  });
  // Whether plain Tab stops on links is a WebKit platform preference.
  await link.focus();
  await page.keyboard.press("Enter");
  await expect(link).toHaveAttribute("data-activated", "true");
});

test("the canvas editor contains wide tables in Preview", async ({ app, page }) => {
  await app.gotoLibrary();
  await app.add("New canvas");
  await page.getByRole("textbox", { name: "Title" }).fill("Draft tables");
  await page.getByRole("textbox", { name: "Body" }).fill(`${wideMarkdown}\n\n${wideMarkdown}`);
  await page.getByRole("tab", { name: "Preview" }).click();
  await expect(page.getByRole("table")).toHaveCount(2);
  await expectKeyboardScroll(page, page.getByRole("table").first(), "Table 1");
  await expect(page.getByRole("group", { name: "Table 2" })).toHaveAttribute("tabindex", "0");
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
});

for (const width of [390, 1280]) {
  test(`a wide question table stays visible before and after answering at ${width}px`, async ({ cadenza, page }) => {
    await page.setViewportSize({ width, height: 844 });
    const key = `wide-question-${width}`;
    const id = await cadenza.seed.post(key, {
      session: "extra",
      title: `Wide question at ${width}px`,
      template: "progress",
      ask: { text: `Consider the results.\n\nEach row is a run.\n\nThe last columns have details.\n\n${wideMarkdown}`, choices: [] },
    });
    const question = cadenza.seed.questions[key];
    await page.goto(`/a/${id}`);
    const open = page.locator(`#ask-${question}`);
    await expectKeyboardScroll(page, open.getByRole("table"), "Table 1");
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
    await open.getByRole("textbox", { name: "Your answer" }).fill("Yes");
    await open.getByRole("button", { name: "Send" }).click();

    const answered = page.locator(`#answered-${question} .cz-asked`);
    const box = answered.locator(".cz-md-scroll");
    await expect(box).toHaveAttribute("tabindex", "0");
    await expect
      .poll(() => box.evaluate((el) => el.getBoundingClientRect().bottom - el.closest(".cz-asked")!.getBoundingClientRect().bottom), {
        message: "the complete scroll box is visible in the answered question",
      })
      .toBeLessThanOrEqual(0);
    await expectKeyboardScroll(page, answered.getByRole("table"), "Table 1");
    expect(await answered.evaluate((el) => el.scrollTop), "Tab did not scroll the question's words away").toBe(0);
  });

  test(`an answered question with a tall table that fits stays at two lines at ${width}px`, async ({ cadenza, page }) => {
    await page.setViewportSize({ width, height: 844 });
    const tallTable = ["| A | B | C |", "| --- | --- | --- |", ...Array.from({ length: 40 }, () => "| 1 | 2 | 3 |")].join("\n");
    const key = `tall-question-${width}`;
    const id = await cadenza.seed.post(key, {
      session: "extra",
      title: `Tall question at ${width}px`,
      template: "progress",
      ask: { text: `Consider the results.\n\nEach row is a run.\n\nThe last column has details.\n\n${tallTable}`, choices: [] },
    });
    const question = cadenza.seed.questions[key];
    await page.goto(`/a/${id}`);
    const open = page.locator(`#ask-${question}`);
    await open.getByRole("textbox", { name: "Your answer" }).fill("Yes");
    await open.getByRole("button", { name: "Send" }).click();

    const answered = page.locator(`#answered-${question} .cz-asked`);
    const box = answered.locator(".cz-md-scroll");
    await expect(box).toHaveAttribute("tabindex", "-1");
    await expect(answered).toHaveCSS("-webkit-line-clamp", "2");
    expect(
      await box.evaluate((el) => el.getBoundingClientRect().top - el.closest(".cz-asked")!.getBoundingClientRect().bottom),
      "the fitting table stays below the two-line summary",
    ).toBeGreaterThanOrEqual(0);
  });
}

test("a wide CSV preview can be read with the keyboard", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const name = "wide-results.csv";
  const files = await uploadFiles(client, [{ name, data: new Blob([[columns, row].join("\n")]), type: "application/octet-stream" }]);
  const { artifact_id } = await client.call("artifact-upload", { body: { title: name, files } });
  await page.goto(`/a/${artifact_id}`);
  await expectKeyboardScroll(page, page.locator(".cz-table"), name);
});

test("a published canvas keeps its table keyboard-accessible", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Public canvas", markdownTable);
  const { link } = await client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto(link!);
  await expectKeyboardScroll(page, page.locator(".summary table"), "Public canvas, table 1");
});

test("the phone viewer can scroll a server-rendered Markdown table", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Phone canvas", markdownTable);
  const thread = await client.call("thread-view", { params: { id } });
  const url = `${cadenza.server.url}/wide-table-phone`;
  await page.route(url, (route) =>
    route.fulfill({
      contentType: "text/html",
      body: buildHostHtml({ serverUrl: cadenza.server.url, theme: "dark", key: "keyboard-test" }),
    }),
  );
  await page.goto(url);
  await page.evaluate(jsCall("render", thread.posts as HostPost[]));
  await expectKeyboardScroll(page, page.locator(".cz-host-summary table"), "Phone canvas, table 1");
});
