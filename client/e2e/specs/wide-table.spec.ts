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

test.use({ viewport: { width: 390, height: 844 } });

async function expectKeyboardScroll(page: Page, table: Locator, name: string) {
  await expect(table).toBeVisible();
  const { violations } = await new AxeBuilder({ page })
    .include(".cz-table-wrap, .cz-md, .post-summary, .summary, .cz-host-summary")
    .withRules(["scrollable-region-focusable"])
    .analyze();
  expect.soft(violations.flatMap((v) => v.nodes.map((n) => `${v.id}: ${n.target.join(" ")}`))).toEqual([]);

  const box = page.getByRole("region", { name, exact: true }).filter({ has: page.getByRole("table") });
  await expect(box).toHaveAttribute("tabindex", "0");
  // Start just before the table in the tab order without depending on the surrounding toolbar.
  await box.evaluate((el) => {
    const before = document.createElement("button");
    el.before(before);
    before.focus();
  });
  await page.keyboard.press("Tab");
  await expect(box).toBeFocused();
  await expect(box).toHaveCSS("outline-style", "solid");
  await expect(box).toHaveCSS("outline-width", "2px");
  await page.keyboard.press("ArrowRight");
  await expect.poll(() => box.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0);
}

test("a wide template table can be read with the keyboard", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("wide-table", {
    session: "s1",
    title: "Wide failures",
    template: "test-report",
    data: { verdict: { tone: "danger", text: "1 failed" }, counts: [{ label: "Failed", value: 1 }], failures: { columns, rows: [row] } },
  });
  await page.goto(`/a/${id}`);
  await expectKeyboardScroll(page, page.locator(".cz-table"), "Failures");
  await page.setViewportSize({ width: 1700, height: 844 });
  const box = page.locator(".cz-table-wrap");
  await expect.poll(() => box.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  await expect(box).not.toHaveAttribute("tabindex", "0");
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(box).toHaveAttribute("tabindex", "0");
});

test("a wide Markdown table inside a template post can be read with the keyboard", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("wide-template-markdown", {
    session: "s1",
    title: "Wide summary",
    template: "progress",
    data: { summary: markdownTable },
  });
  await page.goto(`/a/${id}`);
  await expectKeyboardScroll(page, page.locator(".cz-md table"), "Summary");
});

test("a wide Markdown table in a canvas can be read with the keyboard", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const body = markdownTable.replace("Column 1 value", "[Read the result](https://example.test/result)");
  const id = await makeCanvas(client, "Wide canvas", body);
  await page.goto(`/a/${id}`);
  await expectKeyboardScroll(page, page.locator(".post-summary table"), "Wide canvas");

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
  await expectKeyboardScroll(page, page.locator(".summary table"), "Public canvas");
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
  await expectKeyboardScroll(page, page.locator(".cz-host-summary table"), "Phone canvas");
});
