// A drawing only loads when requested. The saved picture and source must both keep Vietnamese letters.
import { readFile } from "node:fs/promises";
import { expect, type Page, type Response } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { writingTest as test } from "./world.ts";

test.use({ serviceWorkers: "block" });
const label = "Tiếng Việt: ẵ ờ ử ỹ đ Ặ ệ ổ ữ";
async function write(page: Page, value: string) {
  const canvas = page.locator(".draw-board canvas").last();
  await expect(canvas).toBeVisible();
  await canvas.dblclick({ position: { x: 200, y: 250 } });
  const input = page.locator("textarea.excalidraw-wysiwyg");
  await expect(input).toBeVisible();
  await page.keyboard.insertText(value);
  await page.keyboard.press("Escape");
}
test("drawing loads on demand, stays local, saves Vietnamese and asks after a stale save", async ({ page, empty, browser }) => {
  await page.clock.install();
  const { url, token } = empty;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  const outside: string[] = [],
    assets: string[] = [];
  await page.route("**/*", (route) => {
    const u = new URL(route.request().url());
    if (u.protocol.startsWith("http") && u.origin !== new URL(url).origin) {
      outside.push(u.origin);
      return route.abort();
    }
    assets.push(u.pathname);
    return route.continue();
  });
  const startup = page.waitForResponse((r) => /\/assets\/index-[^/]+\.js$/.test(r.url()));
  await page.goto(url);
  expect((await (await startup).text()).match(/assets\/drawing-[\w-]+\.(js|css)/g)).toBeNull();
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  const add = page.getByRole("button", { name: "Add a note or files" }).first();
  await add.click();
  const start = page.getByRole("menuitem", { name: "New drawing" });
  await expect(start).toBeVisible();
  expect(assets.filter((path) => /drawing|excalidraw|\/engine-/i.test(path))).toEqual([]);
  await start.click();
  await write(page, label);
  const editor = page.locator(".draw-page");
  await expect.soft(editor.locator(".default-sidebar-trigger")).not.toBeVisible();
  await editor.getByLabel("Title").fill("Hà Nội");
  const save = editor.getByText("Save", { exact: true });
  await save.press("Enter");
  await expect(editor.getByRole("status")).toHaveText("Saved · version 1");
  expect.soft(await save.evaluate((el) => el === document.activeElement), "Save keeps focus").toBe(true);
  await editor.getByText("Done").click();
  await expect(page).toHaveURL(/\/a\//);
  // Not waited for from before the reload: the picture's time would then pass while the page itself starts. The last one
  // counts, for the page before may still have fetched it too.
  const pictures: Response[] = [];
  page.on("response", (r) => {
    if (r.url().includes("/blob/") && r.request().resourceType() === "fetch") pictures.push(r);
  });
  await page.reload();
  const image = page.locator(".cz-pick-area img").first();
  await expect(image).toHaveAttribute("alt", label);
  await expect(image).toHaveAttribute("src", /^blob:/);
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  expect(await pictures.at(-1)!.text()).toContain(label);
  // A few words stay the size they were written; a hair narrower would round to -0, which is not 0 here.
  expect
    .soft(await image.evaluate((img: HTMLImageElement) => Math.round(Math.abs(img.getBoundingClientRect().width - img.naturalWidth))))
    .toBe(0);
  await image.click();
  await expect(page.locator(".cz-over-plate img")).toHaveAttribute("src", /^blob:/);
  expect.soft(await page.locator(".cz-over-head").textContent()).toContain("Hà Nội · version 1");
  await page.keyboard.press("Escape");
  const scene = page.waitForResponse((r) => r.url().includes("/blob/") && r.request().resourceType() === "fetch");
  const edit = page.getByRole("button", { name: "Edit", exact: true });
  await edit.press("Enter");
  await editor.waitFor();
  expect.soft(await editor.evaluate((el) => el.contains(document.activeElement))).toBe(true);
  expect((await (await scene).json()).elements[0]).toMatchObject({ text: label, fontFamily: 6 });
  await expect(editor.getByRole("status")).toHaveText("Saved · version 1");
  await write(page, "Huế");
  const other = await browser.newContext({ serviceWorkers: "block" });
  try {
    await other.addCookies([{ name: sessionCookie, value: token, url }]);
    const tab = await other.newPage();
    await tab.goto(page.url());
    await tab.getByRole("button", { name: "Edit", exact: true }).click();
    await write(tab, "Đà Nẵng");
    await tab.locator(".draw-bar").getByText("Save", { exact: true }).click();
    await expect(tab.locator(".draw-bar [role=status]")).toHaveText("Saved · version 2");
  } finally {
    await other.close();
  }
  await editor.getByText("Save", { exact: true }).click();
  await expect(editor.getByText(/Keep mine as version/)).toBeVisible();
  await checkConflict(page);
  await editor.getByText("Keep mine as version 3").press("Enter");
  await expect(editor.getByRole("status")).toHaveText("Saved · version 3");
  await page.clock.fastForward(3500);
  expect.soft(await save.evaluate((el) => el === document.activeElement), "Keep mine returns to Save").toBe(true);
  expect(outside).toEqual([]);
});

test("a wide imported drawing opens with both ends visible on a narrow screen", async ({ page, empty }) => {
  const { url, token } = empty;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(url);
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  const photo = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 40;
    const ctx = canvas.getContext("2d")!;
    ctx.fillStyle = "#0000ff";
    ctx.fillRect(0, 0, 40, 40);
    return canvas.toDataURL();
  });
  const input = {
    type: "excalidraw",
    version: 2,
    files: { photo: { id: "photo", mimeType: "image/png", dataURL: photo, created: 1 } },
    elements: [
      { type: "image", id: "pic", fileId: "photo", status: "saved", x: 200, y: 20, width: 80, height: 80, scale: [1, 1] },
      ...[0, 440].map((x) => ({
        type: "rectangle",
        id: `r${x}`,
        link: "https://example.org/" + "wide".repeat(100),
        x,
        y: 50,
        width: 100,
        height: 100,
        fillStyle: "solid",
        backgroundColor: "#e03131",
        strokeColor: "#e03131",
      })),
    ],
  };
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  const file = page.waitForEvent("filechooser");
  await page.getByRole("menuitem", { name: /Upload files/ }).click();
  await (await file).setFiles({ name: "wide.excalidraw", mimeType: "application/json", buffer: Buffer.from(JSON.stringify(input)) });
  await expect(page.getByLabel("Add as a drawing you can edit")).toBeChecked();
  expect.soft(await page.getByRole("textbox", { name: "Name" }).inputValue()).toBe("wide");
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await checkLibraryAndHeader(page, url);
  await page.locator(".cz-pick-area img").first().click();
  const plate = page.locator(".cz-over-plate");
  await expect(plate).toBeVisible();
  expect.soft((await plate.boundingBox())!.width).toBeCloseTo((await page.locator(".cz-over-stage").boundingBox())!.width, 0);
  expect.soft(await plate.evaluate((el) => getComputedStyle(el).boxShadow)).toBe("none");
  // A white plate peeks out above and below a dark SVG at fractional heights.
  expect.soft(await plate.evaluate((el) => getComputedStyle(el).backgroundColor)).toBe("rgba(0, 0, 0, 0)");
  await page.keyboard.press("Escape");
  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: "Download" }).click();
  const downloaded = await downloading;
  const doc = JSON.parse(await readFile(await downloaded.path(), "utf8"));
  expect(doc.files.photo.dataURL).toMatch(/^data:image\//);
  await downloaded.delete();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  const canvas = page.locator(".draw-board canvas").first();
  await expect(canvas).toBeVisible();
  const bar = page.locator(".draw-bar");
  const back = await bar.getByRole("button", { name: "Back" }).boundingBox();
  expect.soft(Math.min(back!.width, back!.height)).toBeGreaterThanOrEqual(44);
  await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
  expect.soft((await bar.boundingBox())!.height).toBeLessThan(200);
  await page.evaluate(() => (document.documentElement.style.fontSize = ""));
  await checkRotationAndLink(page);
});

async function checkRotationAndLink(page: Page) {
  const canvas = page.locator(".draw-board canvas").first();
  const ends = () =>
    canvas.evaluate((el: HTMLCanvasElement) => {
      const { width, height } = el;
      const pixels = el.getContext("2d")!.getImageData(0, 0, width, height).data;
      let left = false,
        right = false;
      for (let i = 0; i < pixels.length; i += 4)
        if (pixels[i]! > 190 && pixels[i + 1]! < 90 && pixels[i + 3]! > 200) {
          if ((i / 4) % width < width * 0.32) left = true;
          else if ((i / 4) % width > width * 0.68) right = true;
        }
      return [left, right];
    });
  await expect.poll(ends).toEqual([true, true]);
  // The left shape's middle, 0 until the board has its height back after the large text and the shapes moved with it.
  const middle = () =>
    canvas.evaluate((el: HTMLCanvasElement) => {
      const { height } = el.getBoundingClientRect();
      const scale = el.height / height;
      const [red, green] = el.getContext("2d")!.getImageData(60 * scale, (height / 2) * scale, 1, 1).data;
      return height === el.closest(".draw-board")!.getBoundingClientRect().height && red! > 190 && green! < 90 ? Math.round(height / 2) : 0;
    });
  await expect.poll(middle).toBeGreaterThan(0);
  await checkLink(page, await middle());
  await page.setViewportSize({ width: 844, height: 390 });
  await expect.poll(ends).toEqual([true, true]);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect.poll(ends).toEqual([true, true]);
}

async function checkLink(page: Page, y: number) {
  await page
    .locator(".draw-board canvas")
    .last()
    .click({ position: { x: 60, y } });
  await page.locator("a.excalidraw-hyperlinkContainer-link").click();
  await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
  const cancel = page.getByRole("button", { name: "Cancel", exact: true });
  const open = page.getByRole("link", { name: "Open", exact: true });
  for (const control of [cancel, open]) {
    const box = (await control.boundingBox())!;
    expect.soft(box.height).toBeGreaterThanOrEqual(44);
    expect.soft(box.y + box.height).toBeLessThanOrEqual(844);
  }
  await page.evaluate(() => (document.documentElement.style.fontSize = ""));
  await cancel.click();
  await page.keyboard.press("Escape");
}

async function checkConflict(page: Page) {
  const editor = page.locator(".draw-page");
  await page.setViewportSize({ width: 390, height: 844 });
  await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
  expect.soft((await editor.locator(".draw-board").boundingBox())!.height).toBeGreaterThan(380);
  const choices = editor.getByRole("alert");
  expect.soft(await choices.evaluate((el) => el.scrollHeight - el.clientHeight)).toBe(0);
}

async function checkLibraryAndHeader(page: Page, url: string) {
  const thumbnail = page.locator(".thumb img").first();
  await page.waitForURL(/\/a\//);
  await page.goto(url);
  await expect(thumbnail).toBeVisible();
  expect.soft(await thumbnail.evaluate((img) => getComputedStyle(img).objectFit)).toBe("contain");
  expect.soft(await thumbnail.evaluate((img) => parseFloat(getComputedStyle(img).paddingLeft))).toBeGreaterThan(0);
  await page.goBack();
  await page.getByRole("button", { name: "Edit", exact: true }).waitFor();
  await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
  expect.soft(await page.evaluate(() => document.body.scrollWidth)).toBe(390);
  await page.evaluate(() => (document.documentElement.style.fontSize = ""));
}

test("first opening offline explains what is missing and recovers", async ({ page, empty }) => {
  const { url, token } = empty;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.goto(url);
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  const start = page.getByRole("menuitem", { name: "New drawing" });
  await expect(start).toBeVisible();
  await page.context().setOffline(true);
  await start.click();
  const dialog = page.getByRole("dialog", { name: "Drawing" });
  await expect(dialog).toContainText("Couldn't get the drawing tools");
  const retry = dialog.getByRole("button", { name: "Try again" });
  await expect(retry).toBeVisible();
  await page.context().setOffline(false);
  await retry.click();
  await expect(dialog.locator("canvas").first()).toBeVisible();
});

test("every tool stays on a phone's screen with very large text", async ({ page, empty }) => {
  await page.context().addCookies([{ name: sessionCookie, value: empty.token, url: empty.url }]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(empty.url);
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: "New drawing" }).click();
  await expect(page.locator(".App-toolbar--mobile")).toBeVisible();
  await page.addStyleTag({ content: "html{font-size:200% !important}" });
  const tools = page.locator(".App-toolbar--mobile :is(label.ToolIcon, button)");
  expect(await tools.count()).toBeGreaterThan(8);
  const off = () => tools.evaluateAll((all) => all.filter((el) => el.getBoundingClientRect().right > innerWidth).length);
  await expect.poll(off).toBe(0);
});
