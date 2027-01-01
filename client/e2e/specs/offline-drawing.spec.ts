import { expect, test, type Page } from "@playwright/test";
import { uploadFiles } from "@cadenza/app-transport";
import { greyPng } from "../src/png.ts";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { startServer, type OwnServer } from "../src/server.ts";

// Drawings on a day without a connection, in an app opened anew: its page comes from the service worker.

let server: OwnServer;
let owner: Awaited<ReturnType<typeof signInOwner>>;

test.beforeEach(async ({ context }) => {
  server = await startServer();
  owner = await signInOwner(server.url);
  await context.addCookies([{ name: sessionCookie, value: owner.token, url: server.url }]);
});

test.afterEach(async () => server?.stop());

const notice = (page: Page) => page.locator(".lib-offline", { hasText: "Can't reach the server." });
const editor = (page: Page) => page.locator(".draw-page");
const add = (page: Page) => page.getByRole("button", { name: "Add a note or files" }).first();
const press = (page: Page, name: string) => editor(page).getByRole("button", { name, exact: true }).click();

async function stored(title: string) {
  const box = { id: "a", type: "rectangle", x: 0, y: 0, width: 40, height: 30 };
  const svg = (fill: string) =>
    new Blob([
      `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 90 60" width="90" height="60"><rect width="90" height="60" fill="${fill}"/></svg>`,
    ]);
  const [file, png, light, dark] = await uploadFiles(owner.client, [
    { name: "map.excalidraw", type: "application/octet-stream", data: new Blob([JSON.stringify({ type: "excalidraw", elements: [box] })]) },
    { name: "map.png", type: "image/png", data: new Blob([new Uint8Array(greyPng(90, 60))]), width: 90, height: 60 },
    { name: "map.svg", type: "application/octet-stream", data: svg("#ffffff") },
    { name: "dark.svg", type: "application/octet-stream", data: svg("#fffffe") },
  ]);
  const body = { title, file: file!, png: png!, svg: light!, svg_dark: dark!, box: [0, 0, 90, 60] as [number, number, number, number] };
  return (await owner.client.call("drawing-new", { body })).artifact_id;
}

/** The app as on any later day: the service worker has its files. */
async function visit(page: Page) {
  await page.goto(server.url);
  await page.waitForFunction(() => !!navigator.serviceWorker.controller);
  await page.reload();
  await add(page).click();
  await page.getByRole("menuitem", { name: "New drawing" }).waitFor();
  await page.keyboard.press("Escape");
}

async function box(page: Page) {
  const canvas = editor(page).locator("canvas").last();
  await expect(canvas).toBeVisible();
  const at = (await canvas.boundingBox())!;
  await page.keyboard.press("Escape");
  await canvas.click({ position: { x: 900, y: 500 } });
  await page.keyboard.press("r");
  await page.mouse.move(at.x + 250, at.y + 200);
  await page.mouse.down();
  await page.mouse.move(at.x + 340, at.y + 260, { steps: 4 });
  await page.mouse.up();
}

const draw = async (page: Page) => {
  await add(page).click();
  await page.getByRole("menuitem", { name: "New drawing" }).click();
};
const kept = (page: Page) => page.getByRole("button", { name: "Train map, not saved" });
const title = (page: Page) => editor(page).getByLabel("Title");

/** Once the server is back the drawing that is open is stored, and is there once. */
async function storedOnce(page: Page) {
  await press(page, "Save them");
  await expect(editor(page).locator(".draw-bar [role=status]")).toHaveText("Saved · version 1");
  const titles = async () => (await owner.client.call("library", {})).items.map((i) => i.title).sort();
  await expect.poll(titles).toEqual(["Seen map", "Train map"]);
}

test("a new drawing the server never got opens from its row while the server is away", async ({ page }) => {
  await stored("Seen map");
  await visit(page);
  await draw(page);
  await box(page);
  // After the board has come: it takes the focus then.
  await title(page).fill("Train map");
  await server.outage(async () => {
    await press(page, "Done");
    await expect(editor(page)).toHaveCount(0);
    await kept(page).click();
    await expect(title(page)).toHaveValue("Train map");
    await page.goto(server.url);
    await kept(page).click();
    await expect(title(page)).toHaveValue("Train map");
  });
  await storedOnce(page);
});

test("an app opened while the server is away offers a new drawing, which is stored once", async ({ page }) => {
  await stored("Seen map");
  await visit(page);
  // The drawing tools come with the first drawing.
  await draw(page);
  await expect(editor(page).locator("canvas").last()).toBeVisible();
  await press(page, "Done");
  await server.outage(async () => {
    await page.goto(server.url);
    await expect(notice(page)).toBeVisible();
    await draw(page);
    await box(page);
    // After the board has come: it takes the focus then.
    await title(page).fill("Train map");
    await press(page, "Done");
    await expect(editor(page)).toHaveCount(0);
    await kept(page).click();
    await expect(title(page)).toHaveValue("Train map");
  });
  await storedOnce(page);
});

test("a kept drawing says why it doesn't open where the drawing tools never were", async ({ page }) => {
  await stored("Seen map");
  await visit(page);
  const draft = { title: "Train map", version: 0, retry: "r", scene: { elements: [], files: {} } };
  await page.evaluate((text) => localStorage.setItem("cadenza.unsent/home/drawing/new", text), JSON.stringify(draft));
  await server.outage(async () => {
    await page.goto(server.url);
    await kept(page).click();
    await expect(editor(page)).toContainText("Couldn't get the drawing tools.");
    await press(page, "Back");
    await expect(kept(page)).toBeVisible();
  });
});
