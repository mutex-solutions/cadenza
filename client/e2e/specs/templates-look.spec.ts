// A block of your own looks the same in its sample, on a page, in a note and on a public page, and nobody reads the server's keys.
import { expect, test } from "../src/fixtures.ts";
import type { FrameLocator, Page } from "@playwright/test";

const plain = {
  name: "plain-card",
  fields: [{ name: "week", type: "text" }],
  html: '<h2>{{week}}</h2><table><tr><td>Sales</td></tr></table><b class="hot">7</b>',
  sample: { week: "Monday" },
};
const cards = [
  // Colours the author named, together and with the theme's own.
  { ...plain, name: "own-card", css: ".hot{background:rgb(255, 240, 200);color:rgb(120, 60, 0)}", seen: false },
  // Dark grey words with nothing named behind them: they stay on white paper.
  { ...plain, name: "paper-card", css: ".hot{color:rgb(60, 60, 60)}", seen: true },
];

interface Look {
  text: string;
  behind: string;
  font: string;
  size: string;
  cell: string;
  hot: string[];
  /** How far in from its frame the block's text starts. */
  edge: number;
}
const lookOf = (frame: FrameLocator): Promise<Look> =>
  frame.locator("h2").evaluate((h2) => {
    const css = (el: Element) => getComputedStyle(el);
    const root = css(document.documentElement);
    const hot = css(document.querySelector(".hot")!);
    return {
      text: css(h2).color,
      behind: root.backgroundColor,
      font: css(h2).fontFamily,
      size: root.fontSize,
      cell: `${css(document.querySelector("td")!).color} ${css(document.querySelector("td")!).fontSize}`,
      hot: [hot.color, hot.backgroundColor],
      edge: h2.getBoundingClientRect().left,
    };
  });

/** How far the block reaches past its frame. A frame of 436.5 px has 437 px inside: a border at the very end would be cut. */
async function cutOff(page: Page, selector: string, frame: FrameLocator): Promise<number> {
  const room = await page
    .locator(selector)
    .first()
    .evaluate((el) => el.getBoundingClientRect().width);
  return (await frame.locator("h2").evaluate((h2) => h2.getBoundingClientRect().right)) - room;
}

const aroundFrame = (page: Page, selector: string) =>
  page
    .locator(selector)
    .first()
    .evaluate((el) => {
      let behind = "";
      for (let at: Element | null = el; at && (!behind || behind === "rgba(0, 0, 0, 0)"); at = at.parentElement)
        behind = getComputedStyle(at).backgroundColor;
      const box = el.closest(".cz-root")!;
      return { behind, text: getComputedStyle(box).color, font: getComputedStyle(box).fontFamily };
    });

for (const colorScheme of ["light", "dark"] as const)
  test(`a block without colours takes the ${colorScheme} page's look, the same in its sample`, async ({ page, cadenza }) => {
    await page.emulateMedia({ colorScheme });
    const { client } = cadenza.owner;
    for (const { seen: _, ...block } of [{ ...plain, seen: false }, ...cards])
      await client.call("catalog-save", { body: { text: JSON.stringify(block), name: block.name } });
    const looks: Record<string, Look[]> = {};
    for (const { name } of [plain, ...cards]) {
      const { artifact_id: id } = await client.call("page-new", {
        body: { template: name, title: `Page of ${name}`, data: { week: "Friday" }, rule: "owner" },
      });
      await page.goto(`/templates/item/block/${name}`);
      const sample = page.frameLocator(".tpl .cz-page:not(.cz-measuring) iframe").first();
      await expect(sample.locator("h2")).toHaveText("Monday");
      const inSample = await lookOf(sample);
      expect(await cutOff(page, ".tpl .cz-page:not(.cz-measuring) iframe", sample), `${name}: cut at its right end`).toBeLessThanOrEqual(0);
      if (name === plain.name) {
        const around = await aroundFrame(page, ".tpl .cz-page");
        expect({ behind: inSample.behind, text: inSample.text, font: inSample.font }).toEqual(around);
      }
      await page.goto(`/a/${id}`);
      const shown = page.frameLocator(".cz-page:not(.cz-measuring) iframe").first();
      await expect(shown.locator("h2")).toHaveText("Friday");
      const onPage = await lookOf(shown);
      if (name === plain.name) {
        const around = await aroundFrame(page, ".cz-page");
        expect({ behind: onPage.behind, text: onPage.text, font: onPage.font }).toEqual(around);
      }
      const { link } = await client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
      await page.goto(link!);
      const open = page.frameLocator("#cz-view .cz-page:not(.cz-measuring) iframe").first();
      await expect(open.locator("h2")).toHaveText("Friday");
      const inPublic = await lookOf(open);
      if (name === plain.name) {
        const around = await aroundFrame(page, "#cz-view .cz-page");
        expect({ behind: inPublic.behind, text: inPublic.text, font: inPublic.font }).toEqual(around);
      }
      looks[name] = [inSample, onPage, inPublic];
      // The app's sample and page agree in everything.
      expect(onPage, name).toEqual(inSample);
    }
    for (const look of [...looks[plain.name]!, ...looks["own-card"]!]) expect(look.edge, "on the edge of the text around it").toBe(0);
    for (const look of looks["paper-card"]!) expect(look.edge, "clear of its paper's edge").toBe(8);
    for (const look of looks["own-card"]!) expect(look.hot).toEqual(["rgb(120, 60, 0)", "rgb(255, 240, 200)"]);
    for (const look of looks["paper-card"]!) {
      expect(look.hot[0]).toBe("rgb(60, 60, 60)");
      expect(look.text, "black on the browser's white paper").toBe("rgb(0, 0, 0)");
      expect(look.font).not.toContain("Times");
    }
  });

test("no reader sees a key of the server's: on the page, a public page, a copy and in an export", async ({ page, cadenza }) => {
  const { client } = cadenza.owner;
  await client.call("catalog-save", { body: { text: JSON.stringify(plain), name: plain.name } });
  const { artifact_id: id } = await client.call("page-new", {
    body: { template: plain.name, title: "Named parts", data: { week: "Friday" }, rule: "owner" },
  });
  for (const [seq, block, data] of [
    [1, plain.name, { week: "Added" }],
    [2, "checklist", { value: [{ text: "Call Lan", done: true }] }],
  ] as const)
    await client.call("page-save", { params: { id }, body: { base_version: seq, add: { at: seq, block, data } } });
  const names = ["Plain card", "Plain card", "Checklist"];
  await page.goto(`/a/${id}`);
  await expect(page.locator(".cz-slot > h3")).toHaveText(names.map((name) => new RegExp(`^${name}`)));
  const { link } = await client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
  const raw = await (await page.request.get(link!)).text();
  const headings = [...raw.matchAll(/<div class="slot"[^>]*><h2>([^<]*)<\/h2>/g)].map((m) => m[1]);
  expect(headings).toEqual(names);
  await page.goto(link!);
  await expect(page.locator("#cz-view .cz-slot > h3")).toHaveText(names);
  expect(await page.locator("body").innerText()).not.toMatch(/added_\d|^(block|value)$/m);
});

test("the chart beside its form changes with the system between light and dark", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/templates/new/block/chart");
  const fill = async (cells: Record<string, string>) => {
    for (const [name, value] of Object.entries(cells)) await page.getByLabel(name, { exact: true }).fill(value);
  };
  await fill({ "Column 1": "Month", "Column 2": "Sold" });
  await fill({ "Row 1, Month": "May", "Row 1, Sold": "7" });
  const bar = page.locator(".pane-page svg .mark-rect path").first();
  const colour = () => bar.evaluate((el) => getComputedStyle(el).fill);
  await expect(bar).toBeVisible();
  const light = await colour();
  await page.emulateMedia({ colorScheme: "dark" });
  await expect.poll(colour).not.toBe(light);
  const dark = await colour();
  await page.reload();
  await expect(bar).toBeVisible();
  expect(dark, "the same as after a reload").toBe(await colour());
});
