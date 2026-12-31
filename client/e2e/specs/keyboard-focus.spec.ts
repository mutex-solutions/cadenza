// The keyboard keeps its place: focus lands somewhere after what had it saves, closes or goes away, and the arrows work
// in every group of choices. Browser rules decide most of this, so it is tested in one.
import type { Locator, Page, Response } from "@playwright/test";
import { canvasText } from "../src/canvas.ts";
import { expect, peopleTest, test } from "../src/fixtures.ts";
import { tabKey } from "../src/keyboard.ts";
import { sendCanvas } from "../src/seed-people.ts";

const answered = (page: Page, method: string, path: RegExp): Promise<Response> =>
  page.waitForResponse((r) => r.request().method() === method && path.test(new URL(r.url()).pathname));
const onPage = (page: Page): Locator => page.locator("body:not(:focus) :focus");

test("the arrows choose what agents may read, and focus stays while it saves", async ({ app, page }) => {
  await app.settings("access");
  const levels = page.locator('input[name="access-level"]');
  await expect(levels.nth(1)).toBeChecked();
  await levels.nth(1).focus();
  const saved = answered(page, "POST", /access\/level$/);
  await page.keyboard.press("ArrowDown");
  await saved;
  await expect(levels.nth(2)).toBeChecked();
  await expect(levels.nth(2)).toBeEnabled();
  await expect(levels.nth(2)).toBeFocused();
  const back = answered(page, "POST", /access\/level$/);
  await page.keyboard.press("ArrowUp");
  await back;
  await expect(levels.nth(1)).toBeChecked();
});

test("a Settings dialog gives focus back, and a switch keeps it while it saves", async ({ app, page }) => {
  await app.settings("access");
  const review = page.getByRole("button", { name: "Review all access you gave" });
  await review.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(review).toBeFocused();

  await app.settings("notifications");
  const quiet = page.getByRole("switch", { name: "Quiet hours" });
  const before = await quiet.getAttribute("aria-checked");
  await quiet.focus();
  const saved = page.waitForResponse((r) => r.request().method() !== "GET" && r.url().includes("notification"));
  await page.keyboard.press("Space");
  await saved;
  await expect(quiet).not.toHaveAttribute("aria-checked", before!);
  await expect(quiet).toBeEnabled();
  await expect(quiet).toBeFocused();
  await page.keyboard.press("Space");
  await expect(quiet).toHaveAttribute("aria-checked", before!);
});

test("the ring around the last row of a group follows its round corners", async ({ app, page }) => {
  await app.settings("server");
  const row = page.getByRole("link", { name: /^Open-source licences/ });
  await row.focus();
  await page.keyboard.press(`Shift+${tabKey(page)}`);
  await page.keyboard.press(tabKey(page));
  await expect(row).toBeFocused();
  const [ring, group] = await row.evaluate((el) => [el, el.closest(".set-cells")!].map((e) => getComputedStyle(e).borderBottomLeftRadius));
  expect(group).not.toBe("0px");
  expect(ring).toBe(group);
});

test("the list of keys scrolls with the keyboard", async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await app.gotoLibrary();
  await expect(app.row(/Checkout tests/).first()).toBeVisible();
  await page.keyboard.press("?");
  const list = app.dialog("Keys").locator(".dlg-b");
  await expect(list).toBeFocused();
  await page.keyboard.press("End");
  await expect.poll(() => list.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
});

test("removing the last filter leaves focus in the page", async ({ app, page }) => {
  await app.gotoLibrary();
  await app.pickFilter(/Yours/);
  await page.keyboard.press("Escape");
  const remove = page.getByRole("button", { name: /^Remove / }).first();
  await remove.focus();
  await page.keyboard.press("Enter");
  await expect(remove).toHaveCount(0);
  await expect(onPage(page)).toHaveCount(1);
});

test("search shows no count before its answer is in", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout tests/).first()).toBeVisible();
  await page.evaluate(() => {
    const said: string[] = [];
    Object.assign(window, { said });
    const line = document.querySelector(".lib-main .lt-sub, .lt-sub")!;
    new MutationObserver(() => said.push(line.querySelector(".cnt")?.textContent ?? "")).observe(line, {
      childList: true,
      subtree: true,
      characterData: true,
    });
  });
  await app.search.pressSequentially("tests", { delay: 60 });
  await expect(app.resultLine).toContainText("match “tests”");
  const said = await page.evaluate(() => (window as unknown as { said: string[] }).said);
  // "13 of 13 match" would be the count from before the search.
  expect(said.filter((s) => /^(\d+) of \1 /.test(s))).toEqual([]);
});

test("the canvas editor, who can read, and deleting keep the keyboard's place", async ({ app, cadenza, page }) => {
  const { client } = cadenza.owner;
  const draft = await client.call("draft-save", { body: { title: "Keyboard canvas", body: "Some text" } });
  const { artifact_id: id } = await client.call("draft-publish", { params: { id: draft.id } });
  await page.goto(`/a/${id}`);
  await expect(page.locator("#main h1").first()).toBeFocused();
  await page.keyboard.press("e");
  await expect(canvasText(page)).toContainText("Some text");
  await expect(canvasText(page)).toBeFocused();
  // What is typed at once goes into the text, under the title.
  await page.keyboard.type("More. ");
  await expect(canvasText(page)).toContainText("More. Some text");
  await expect(page.locator("#main h1").first()).toHaveText("Keyboard canvas");
  // Tab leaves the text for the page's controls: it is not kept in the editor.
  await page.keyboard.press("Shift+Tab");
  await expect(canvasText(page)).not.toBeFocused();
  await page.getByRole("button", { name: /Back/ }).press("Enter");
  await expect(page.locator("#main h1").first()).toBeVisible();

  await page.keyboard.press("w");
  const choices = page.getByRole("dialog").getByRole("radio");
  await choices.first().focus();
  await page.keyboard.press("ArrowDown");
  await expect(choices.nth(1)).toBeFocused();
  const saved = page.waitForResponse((r) => r.request().method() !== "GET" && r.url().includes("/access"));
  await page.keyboard.press("Enter");
  await saved;
  await expect(choices.nth(1)).toHaveAttribute("aria-checked", "true");
  await expect(choices.nth(1)).toBeEnabled();
  await expect(choices.nth(1)).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);

  await page.keyboard.press("d");
  await page.getByRole("dialog").getByRole("button", { name: "Delete" }).press("Enter");
  await expect(app.heading(/^Library/)).toBeVisible();
  await expect(onPage(page)).toHaveAttribute("data-row", /.*/);
});

peopleTest("accepting a share leaves focus in the page", async ({ app, cadenza, page }) => {
  // From someone of its own: other tests need the request that is seeded.
  const { client } = await cadenza.people!.join("lan", "Lan Pham");
  await sendCanvas(client, "Focus after accepting");
  await app.gotoLibrary();
  const accept = page
    .getByRole("listitem")
    .filter({ hasText: "Lan Pham" })
    .getByRole("button", { name: /Accept once/ });
  await accept.focus();
  await page.keyboard.press("Enter");
  await expect(accept).toHaveCount(0);
  await expect(onPage(page)).toHaveCount(1);
});

test("arrows pressed fast choose the last one, and focus stays on it", async ({ app, page }) => {
  await page.route("**/access/level", async (r) => {
    await new Promise((ok) => setTimeout(ok, 300)); // a server that takes a moment
    await r.continue();
  });
  await app.settings("access");
  const levels = page.locator('input[name="access-level"]');
  await expect(levels.nth(1)).toBeChecked();
  await levels.nth(1).focus();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await expect(levels.nth(3)).toBeFocused();
  await expect(page.getByRole("group", { name: "What agents can read without asking" })).toHaveAttribute("aria-busy", "false");
  await expect(levels.nth(3)).toBeChecked();
  await expect(levels.nth(3)).toBeFocused();
  // Undo goes back to where it started, not to the one passed on the way.
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(levels.nth(1)).toBeChecked();
});
