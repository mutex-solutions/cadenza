// What a new person sees first, where only a browser can tell: a checklist as others read it, as its owner reads and
// writes it, and the tools of a note on a phone.
import type { Locator, Page } from "@playwright/test";
import { canvasText, makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest, test } from "../src/fixtures.ts";

const LONG = "Print the papers for twelve people, both sides, stapled, with the newest price list of this quarter";
const LIST = `First line\n\n- [ ] Book the room\n- [x] ${LONG}\n- [ ] Coffee\n\nThank you.`;

/** How far each line of an element's text starts from the left edge of `from`, in whole pixels. */
const lineStarts = (item: Locator, from: Locator) =>
  from
    .evaluate((el) => el.getBoundingClientRect().left)
    .then((edge) =>
      item.evaluate((el, edge) => {
        const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
        const starts = new Map<number, number>();
        for (let node = walk.nextNode(); node; node = walk.nextNode()) {
          const range = document.createRange();
          const words = node.textContent ?? "";
          for (let i = 0; i < words.length; i++) {
            if (!words[i]!.trim()) continue;
            range.setStart(node, i);
            range.setEnd(node, i + 1);
            const box = range.getBoundingClientRect();
            const row = Math.round(box.top / 8);
            starts.set(row, Math.min(starts.get(row) ?? Infinity, Math.round(box.left - edge)));
          }
        }
        return [...starts.values()];
      }, edge),
    );

/** The long item wraps, and every line of it starts at the same place, right of the box. */
async function hangs(item: Locator, box: Locator, column: Locator) {
  const edge = await column.evaluate((el) => el.getBoundingClientRect().left);
  const at = (await box.boundingBox())!;
  expect(Math.abs(at.x - edge), "the box is at the text's left edge").toBeLessThanOrEqual(1);
  const starts = await lineStarts(item, column);
  expect(starts.length).toBeGreaterThan(1);
  expect(Math.min(...starts)).toBeGreaterThan(at.width);
  expect(Math.max(...starts) - Math.min(...starts), `lines start at ${starts.join(", ")}`).toBeLessThanOrEqual(4);
}

const phone = (page: Page) => page.setViewportSize({ width: 390, height: 844 });

test("a long checklist item wraps under its words, in the page and while one writes", async ({ page, cadenza }) => {
  await phone(page);
  const id = await makeCanvas(cadenza.owner.client, "Team day", LIST);
  await page.goto(`/a/${id}`);
  const read = page.getByRole("listitem").filter({ hasText: "Print the papers" });
  await hangs(read, read.getByRole("checkbox"), page.locator(".post-summary, .cz-md").filter({ has: read }).last());
  await page.goto(`/a/${id}/edit`);
  const line = canvasText(page).locator(".cm-line").filter({ hasText: "Print the papers" });
  await hangs(line, line.getByRole("checkbox"), canvasText(page).locator(".cm-line").first());
});

test("a checklist item in Arabic keeps its box, on the right, while one writes", async ({ page, cadenza }) => {
  await phone(page);
  const words = "احجز الغرفة الكبيرة في الطابق الثاني ليوم الاثنين القادم للجميع من فضلك";
  const id = await makeCanvas(cadenza.owner.client, "Team day", `First line\n\n- [ ] ${words}\n\nThank you.`);
  await page.goto(`/a/${id}/edit`);
  const line = canvasText(page).locator(".cm-line").filter({ hasText: words });
  const [row, box] = [(await line.boundingBox())!, (await line.getByRole("checkbox").boundingBox())!];
  expect(Math.abs(row.x + row.width - box.x - box.width)).toBeLessThanOrEqual(1);
});

test("who can read it is said to the end on a phone with twice the text size", async ({ page, cadenza }) => {
  await phone(page);
  const id = await makeCanvas(cadenza.owner.client, "Team day", "Words");
  await page.goto(`/a/${id}`);
  await page.addStyleTag({ content: "html { font-size: 200% !important }" });
  const words = page.locator(".cz-access-line span").first();
  await expect(words).toHaveText("Agents see the title");
  expect(await words.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
});

test("the tools of a note stay under the bar on a phone while one writes at the end", async ({ page, cadenza }) => {
  await phone(page);
  const id = await makeCanvas(cadenza.owner.client, "Long note", Array.from({ length: 60 }, (_, i) => `Line ${i}`).join("\n\n"));
  await page.goto(`/a/${id}/edit`);
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.type(" and more");
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(500);
  const undo = page.getByRole("button", { name: "Undo" });
  const bar = (await page.locator(".cz-art-nav").boundingBox())!;
  expect((await undo.boundingBox())!.y).toBeGreaterThanOrEqual(bar.y + bar.height);
  expect((await undo.boundingBox())!.y).toBeLessThan(bar.y + bar.height + 20);
  // The caret never goes behind them.
  await page.keyboard.press("ControlOrMeta+Home");
  for (let i = 0; i < 40; i++) await page.keyboard.press("ArrowDown");
  for (let i = 0; i < 30; i++) await page.keyboard.press("ArrowUp");
  const tools = (await page.getByRole("toolbar", { name: "Insert" }).boundingBox())!;
  const caret = await page.evaluate(() => {
    const at = getSelection()!.getRangeAt(0);
    const on = at.startContainer instanceof Element ? at.startContainer : at.startContainer.parentElement!;
    return (at.getClientRects()[0] ?? on.getBoundingClientRect()).top;
  });
  expect(caret).toBeGreaterThanOrEqual(tools.y + tools.height - 1);
});

peopleTest("a checklist sent to somebody has its boxes at the left edge and no dots", async ({ page, cadenza }) => {
  await phone(page);
  const sam = await cadenza.people!.join("sam", "Sam");
  const id = await makeCanvas(sam.client, "Team day", LIST);
  await sam.client.call("copy-send", { params: { id }, body: { to: "@yuki" } });
  const { items } = await cadenza.owner.client.call("shared", {});
  const copy = items.find((it) => it.from.name === "Sam")!;
  await cadenza.owner.client.call("shared-decide", { params: { id: copy.id }, body: { decision: "once" } });
  const accepted = (await cadenza.owner.client.call("shared", {})).items.find((it) => it.id === copy.id)!;
  await page.goto(accepted.link!);
  const item = page.getByRole("listitem").filter({ hasText: "Print the papers" });
  await expect(item).toHaveCSS("list-style-type", "none");
  await hangs(item, item.getByRole("checkbox"), page.locator(".summary"));
  await expect(item).toHaveCSS("text-decoration-line", "line-through");
});

peopleTest(
  "the address an invitation went to is shown to its last letter on a phone with twice the text size",
  async ({ app, page, cadenza }) => {
    await phone(page);
    const id = await makeCanvas(cadenza.owner.client, "Team day", "Words");
    await page.goto(`/a/${id}`);
    await app.moreMenu("Share");
    await app.share.getByRole("combobox", { name: "Email or @name" }).fill("tran.thi.mai.phuong@congty-xaydung-hoabinh.example");
    await app.share.getByRole("button", { name: /^Send/ }).click();
    await page.addStyleTag({ content: "html { font-size: 200% !important }" });
    const said = app.share.locator("p.note").filter({ hasText: "congty-xaydung-hoabinh.example" });
    await expect(said).toBeVisible();
    expect(await said.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
  },
);
