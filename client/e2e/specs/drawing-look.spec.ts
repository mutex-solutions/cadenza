// How a drawing looks and what its editor offers, in a browser: colours, sizes and menus come from stylesheets.
import { inflateSync } from "node:zlib";
import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import { sessions } from "../src/scenario.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

const label = { type: "text", id: "t1", x: 50, y: 30, width: 110, height: 25, text: "Harbour", fontSize: 20, fontFamily: 6 };
const scene = { type: "excalidraw", elements: [{ type: "rectangle", id: "r1", x: 0, y: 0, width: 220, height: 90 }, label] };

async function add(page: Page, item: "New drawing" | "Upload files") {
  await page.goto("/");
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: item }).click();
}

async function upload(page: Page, asDrawing: boolean) {
  const file = page.waitForEvent("filechooser");
  await add(page, "Upload files");
  await (await file).setFiles({ name: "map.excalidraw", mimeType: "application/json", buffer: Buffer.from(JSON.stringify(scene)) });
  await page.getByLabel("Add as a drawing you can edit").setChecked(asDrawing);
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await page.waitForURL(/\/a\//);
}

/** The colour near a corner of a picture or the board, as it is on the screen. */
async function corner(page: Page, selector: string): Promise<number[]> {
  const box = (await page.locator(selector).first().boundingBox())!;
  const png = await page.screenshot({ clip: { x: box.x + 6, y: box.y + box.height - 10, width: 2, height: 2 } });
  const data: Buffer[] = [];
  for (let at = 8; at < png.length; at += 12 + png.readUInt32BE(at))
    if (png.toString("latin1", at + 4, at + 8) === "IDAT") data.push(png.subarray(at + 8, at + 8 + png.readUInt32BE(at)));
  // The first pixel of a PNG comes after the byte for its row, and no filter changes it.
  return [...inflateSync(Buffer.concat(data)).subarray(1, 4)];
}

test("a drawing takes the theme's dark sheet and stays at its own size", async ({ page }) => {
  await upload(page, true);
  const look = (scheme: string, appearance: string) =>
    page.evaluate((l) => localStorage.setItem("cadenza.look", JSON.stringify(l)), { scheme, appearance });
  const picture = page.locator(".cz-pick-area img").first();
  const nord = [46, 52, 64];
  /** How far the colour there is from the theme's. Firefox rounds a picture's colours one step down. */
  const off = async (selector: string) => Math.max(...(await corner(page, selector)).map((c, i) => Math.abs(c - nord[i]!)));
  await look("nord", "dark");
  await page.reload();
  await expect.poll(() => picture.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(268);
  expect((await picture.boundingBox())!.width).toBe(268);
  expect((await page.locator(".cz-pick-area").first().boundingBox())!.width).toBe(268);
  expect(await off(".cz-pick-area img")).toBeLessThanOrEqual(1);
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect.poll(() => off(".draw-board")).toBeLessThanOrEqual(1);
  await page.getByRole("button", { name: "Done", exact: true }).click();
  // On a narrow screen a wide one still fits.
  await page.setViewportSize({ width: 240, height: 700 });
  expect((await picture.boundingBox())!.width).toBeLessThan(240);
  await look("nord", "light");
  await page.reload();
  await expect.poll(() => corner(page, ".cz-pick-area img")).toEqual([255, 255, 255]);
});

test.describe("on a screen with two pixels to a point", () => {
  test.use({ deviceScaleFactor: 2 });

  test("an uploaded drawing has its own size, for everybody who opens it", async ({ page }) => {
    await upload(page, true);
    const picture = page.locator(".cz-pick-area img").first();
    for (const colorScheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme });
      await page.reload();
      await expect.poll(() => picture.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(268);
      expect((await picture.boundingBox())!.width).toBe(268);
    }
  });
});

test("the editor offers only tools whose shapes can be saved", async ({ page }) => {
  await add(page, "New drawing");
  await page.locator(".App-toolbar__extra-tools-trigger").first().click();
  const menu = page.locator(".App-toolbar__extra-tools-dropdown");
  await expect(menu).toBeVisible();
  expect((await menu.innerText()).split("\n").filter((line) => line.trim().length > 1)).toEqual(["Frame tool", "Laser pointer"]);
});

test("a new drawing kept offline has its row, and saves from there", async ({ page, context }) => {
  await add(page, "New drawing");
  await page
    .locator(".draw-board canvas")
    .last()
    .dblclick({ position: { x: 200, y: 250 } });
  await page.keyboard.insertText("Pier");
  await page.keyboard.press("Escape");
  const editor = page.locator(".draw-page");
  await editor.getByLabel("Title").fill("Drawn offline");
  await context.setOffline(true);
  await editor.getByRole("button", { name: "Save" }).click();
  await editor.getByRole("button", { name: "Done" }).click();
  await expect(editor).toBeHidden();
  const row = page.getByRole("button", { name: "Drawn offline, not saved" });
  await expect(row).toBeVisible();
  await context.setOffline(false);
  await page.reload();
  await row.click();
  await editor.getByRole("button", { name: "Save them" }).click();
  await expect(editor.getByRole("status")).toHaveText("Saved · version 1");
  await editor.getByRole("button", { name: "Done" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Drawn offline");
  await page.goto("/");
  await expect(page.getByRole("link", { name: /^Drawn offline/ }).first()).toBeVisible();
  await expect(row).toBeHidden();
});

test("Edit as drawing stands apart from the line before it", async ({ page }) => {
  await upload(page, false);
  const button = page.getByRole("button", { name: "Edit as drawing" });
  await expect(button).toBeVisible();
  const gap = await button.evaluate((el) => {
    const range = document.createRange();
    range.setStart(el.parentElement!, 0);
    range.setEndBefore(el);
    return el.getBoundingClientRect().left - range.getBoundingClientRect().right;
  });
  expect(gap).toBeGreaterThanOrEqual(8);
});

test("Edit pressed at once begins from the version an agent just saved", async ({ app, page }) => {
  const machine = app.agentMachine("s1");
  const agent = app.agent("s1");
  const file = await machine.file(sessions.s1, "map.excalidraw", JSON.stringify(scene));
  const { thread } = await agent.json<{ thread: string }>(["post", file, "--title", "Map"]);
  await page.goto(`/a/${thread}`);
  await expect(page.getByRole("button", { name: "Edit", exact: true })).toBeVisible();
  // The next visit holds back every read, so Edit needs the local copy, which can lag behind the button.
  await page.waitForFunction(
    (id) =>
      new Promise<boolean>((done, fail) => {
        const open = indexedDB.open("cadenza", 1);
        open.onerror = () => fail(open.error);
        open.onsuccess = () => {
          const get = open.result.transaction("kv").objectStore("kv").get("sync:v1");
          open.result.close();
          get.onerror = () => fail(get.error);
          get.onsuccess = () => done(!!get.result?.threads?.[id]);
        };
      }),
    thread,
  );
  await page.goto("about:blank");
  const change = await machine.file(sessions.s1, "change.json", JSON.stringify({ set: [{ id: "t1", text: "Pier" }] }));
  await agent.json(["draw", thread, "1", change]);
  // Three reads of it: the page's, the one Edit asks for, and a newer one for the change the live stream tells of. That
  // one makes the store give its old copy for the others.
  const reads: (() => void)[] = [];
  let follow!: () => void;
  const followed = new Promise<void>((done) => (follow = done));
  await page.route("**/api/v1/events/stream*", async (route) => {
    await followed;
    await route.continue();
  });
  await page.route(`**/api/v1/threads/${thread}`, async (route) => {
    await new Promise<void>((done) => reads.push(done));
    await route.continue();
  });
  await page.goto(`/a/${thread}`);
  await expect.poll(() => reads.length).toBe(1);
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect.poll(() => reads.length).toBe(2);
  follow();
  await expect.poll(() => reads.length).toBe(3);
  reads[0]!();
  reads[1]!();
  const editor = page.locator(".draw-page");
  await expect(editor.locator(".draw-board canvas").first()).toBeVisible();
  expect(await editor.getByRole("status").filter({ hasText: "version" }).textContent()).toBe("Saved · version 2");
  reads[2]!();
});
