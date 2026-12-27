// A drawing only loads when requested. The saved picture and source must both keep Vietnamese letters.
import { readFile } from "node:fs/promises";
import { expect, type Page } from "@playwright/test";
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
  await page.getByRole("button", { name: "Do it later" }).click();
  const add = page.getByRole("button", { name: "Add a canvas or files" }).first();
  await add.click();
  const start = page.getByRole("menuitem", { name: "New drawing" });
  await expect(start).toBeVisible();
  expect(assets.filter((path) => /drawing|excalidraw|\/engine-/i.test(path))).toEqual([]);
  await start.click();
  await write(page, label);
  const editor = page.locator(".draw-page");
  await expect.soft(editor.locator(".default-sidebar-trigger")).not.toBeVisible();
  await editor.getByLabel("Title").fill("Hà Nội");
  await editor.getByText("Save", { exact: true }).click();
  await expect(editor.getByRole("status")).toHaveText("Saved · version 1");
  await editor.getByText("Done").click();
  await expect(page).toHaveURL(/\/a\//);
  const svg = page.waitForResponse((r) => r.url().includes("/blob/") && r.request().resourceType() === "fetch");
  await page.reload();
  const image = page.locator(".cz-pick-area img").first();
  await expect(image).toHaveAttribute("alt", label);
  await expect(image).toHaveAttribute("src", /^blob:/);
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  expect(await (await svg).text()).toContain(label);
  expect
    .soft(
      await image.evaluate(
        (img) => img.getBoundingClientRect().width / (img.closest(".cz-attachment")?.getBoundingClientRect().width ?? 1),
      ),
    )
    .toBeGreaterThan(0.95);
  await image.click();
  await expect(page.locator(".cz-over-plate img")).toHaveAttribute("src", /^blob:/);
  expect.soft(await page.locator(".cz-over-head").textContent()).toContain("Hà Nội · version 1");
  await page.keyboard.press("Escape");
  const scene = page.waitForResponse((r) => r.url().includes("/blob/") && r.request().resourceType() === "fetch");
  await page.getByRole("button", { name: "Edit", exact: true }).click();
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
  await editor.getByText("Keep mine as version 3").click();
  await expect(editor.getByRole("status")).toHaveText("Saved · version 3");
  expect(outside).toEqual([]);
});

test("a wide imported drawing opens with both ends visible on a narrow screen", async ({ page, empty }) => {
  const { url, token } = empty;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(url);
  await page.getByRole("button", { name: "Do it later" }).click();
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
  await page.getByRole("button", { name: "Add a canvas or files" }).first().click();
  const file = page.waitForEvent("filechooser");
  await page.getByRole("menuitem", { name: /Upload files/ }).click();
  await (await file).setFiles({ name: "wide.excalidraw", mimeType: "application/json", buffer: Buffer.from(JSON.stringify(input)) });
  await expect(page.getByLabel("Add as a drawing you can edit")).toBeChecked();
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await checkLibraryAndHeader(page, url);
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
  await expect
    .poll(() =>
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
      }),
    )
    .toEqual([true, true]);
});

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
  await page.goBack();
  await page.getByRole("button", { name: "Edit", exact: true }).waitFor();
  await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
  expect.soft(await page.evaluate(() => document.body.scrollWidth)).toBe(390);
  await page.evaluate(() => (document.documentElement.style.fontSize = ""));
}
