// Drawings on a bad connection: nothing drawn is lost without a question, and nothing is stored twice.
import { expect, type Page } from "@playwright/test";
import { createClient, uploadFiles } from "@cadenza/app-transport";
import { makeCanvas } from "../canvas.ts";
import { sessionCookie } from "../owner.ts";
import { writingTest as test, type World } from "./world.ts";

test.use({ serviceWorkers: "block" });

const editor = (page: Page) => page.locator(".draw-page");
const status = (page: Page) => editor(page).locator(".draw-bar [role=status]");
const press = (page: Page, name: string) => editor(page).getByRole("button", { name, exact: true }).click();
const api = ({ url, token }: World) => createClient({ baseUrl: url, token: () => token, showsAuthors: "always", showsDrawings: true });

async function signIn(page: Page, { url, token }: World) {
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.goto(url);
  await page.getByRole("button", { name: "Not now", exact: true }).click();
}

async function newDrawing(page: Page) {
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: "New drawing" }).click();
}

/** A box, with its left upper corner at x on the board. */
async function box(page: Page, x: number) {
  const canvas = editor(page).locator("canvas").last();
  await expect(canvas).toBeVisible();
  const at = (await canvas.boundingBox())!;
  await page.keyboard.press("Escape");
  await canvas.click({ position: { x: 900, y: 500 } });
  await page.keyboard.press("r");
  await page.mouse.move(at.x + x, at.y + 200);
  await page.mouse.down();
  await page.mouse.move(at.x + x + 90, at.y + 260, { steps: 4 });
  await page.mouse.up();
  await expect(status(page)).toHaveText(/Not saved yet|Offline/);
}

/**
 * The server stores the next save and its answer doesn't arrive. The same save sent again waits on the line until the
 * returned function lets it, and what follows, through.
 */
async function loseAnswer(page: Page) {
  let lost = false;
  let through = () => {};
  const open = new Promise<void>((go) => (through = go));
  await page.route(/\/api\/v1\/artifacts\/(drawings|[^/]+\/drawing)$/, async (route) => {
    if (lost) {
      await open;
      // Its page may be gone by now.
      return route.fallback().catch(() => undefined);
    }
    lost = true;
    expect((await route.fetch()).ok()).toBe(true);
    await route.abort();
  });
  return through;
}

/** Each drawing by its title, with how many shapes each version has. */
async function stored(world: World) {
  const client = api(world);
  const { items } = await client.call("library", {});
  return Promise.all(
    items
      .filter((i) => i.kind === "drawing")
      .map(async (i) => {
        const { posts } = await client.call("thread-view", { params: { id: i.id } });
        return { title: i.title, shapes: posts.map((p) => p.attachments.find((a) => a.file?.drawing)?.file?.drawing?.shapes) };
      }),
  );
}

test("signing out asks before it deletes a kept drawing", async ({ page, empty }) => {
  await signIn(page, empty);
  await newDrawing(page);
  await box(page, 250);
  await page.context().setOffline(true);
  await press(page, "Done");
  await expect(editor(page)).toHaveCount(0);
  await page.context().setOffline(false);
  await page.goto(`${empty.url}/settings/server`);
  await page.getByRole("button", { name: "Sign out", exact: true }).first().click();
  const question = page.getByRole("dialog", { name: "Sign out?" });
  await expect(question).toContainText("Not sent yet: 1 drawing. Signing out deletes it from this browser.");
  await question.getByRole("button", { name: "Stay signed in" }).click();
  await page.goto(empty.url);
  await newDrawing(page);
  await expect(editor(page)).toContainText("You have changes that aren't saved.");
});

test("a new drawing whose first save was not answered stays one drawing", async ({ page, empty }) => {
  await signIn(page, empty);
  await newDrawing(page);
  await editor(page).getByLabel("Title").fill("Train map");
  await box(page, 250);
  const through = await loseAnswer(page);
  await press(page, "Save");
  await expect(status(page)).toHaveText("Not saved yet · trying again");
  await editor(page).getByLabel("Title").fill("Tram map");
  await box(page, 450);
  await expect(status(page)).toHaveText("Not saved yet · trying again");
  through();
  // By itself: nobody presses Save again.
  await expect(status(page)).toHaveText("Saved · version 2");
  await expect.poll(() => stored(empty)).toEqual([{ title: "Tram map", shapes: [1, 2] }]);
});

test("a save that was not answered is no conflict with yourself, also after a reload", async ({ page, empty }) => {
  await signIn(page, empty);
  await newDrawing(page);
  await editor(page).getByLabel("Title").fill("Train map");
  await box(page, 250);
  await press(page, "Save");
  await expect(status(page)).toHaveText("Saved · version 1");
  await box(page, 450);
  const through = await loseAnswer(page);
  await press(page, "Save");
  await expect(status(page)).toHaveText("Not saved yet · trying again");
  await box(page, 650);
  const [drawing] = (await api(empty).call("library", {})).items.filter((i) => i.kind === "drawing");
  await goAway(page);
  through();
  await page.goto(`${empty.url}/a/${drawing!.id}`);
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await press(page, "Save them");
  await expect(status(page)).toHaveText("Saved · version 3");
  await expect(editor(page).getByRole("alert")).toHaveCount(0);
  expect(await stored(empty)).toEqual([{ title: "Train map", shapes: [1, 2, 3] }]);
});

/** This browser goes without a word: leaving would send what waits. */
async function goAway(page: Page) {
  await page.context().setOffline(true);
  page.on("dialog", (d) => void d.accept());
  await page.goto("about:blank");
  await page.context().setOffline(false);
}

test("a newer version after a save that was not answered is a question, and no stroke is lost", async ({ page, empty, browser }) => {
  await signIn(page, empty);
  await newDrawing(page);
  await editor(page).getByLabel("Title").fill("Train map");
  await box(page, 250);
  await press(page, "Save");
  await expect(status(page)).toHaveText("Saved · version 1");
  await box(page, 450);
  const through = await loseAnswer(page);
  await press(page, "Save");
  await expect(status(page)).toHaveText("Not saved yet · trying again");
  await box(page, 650);
  const [drawing] = (await api(empty).call("library", {})).items.filter((i) => i.kind === "drawing");
  await goAway(page);

  const address = `${empty.url}/a/${drawing!.id}`;
  const other = await browser.newContext({ serviceWorkers: "block", viewport: page.viewportSize() });
  try {
    await other.addCookies([{ name: sessionCookie, value: empty.token, url: empty.url }]);
    const tab = await other.newPage();
    await tab.goto(address);
    await tab.getByRole("button", { name: "Edit", exact: true }).click();
    await expect(status(tab)).toHaveText("Saved · version 2");
    for (const x of [350, 550]) await box(tab, x);
    await press(tab, "Save");
    await expect(status(tab)).toHaveText("Saved · version 3");
  } finally {
    await other.close();
  }

  through();
  await page.goto(address);
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await press(page, "Save them");
  await press(page, "Keep mine as version 4");
  await expect(status(page)).toHaveText("Saved · version 4");
  expect(await stored(empty)).toEqual([{ title: "Train map", shapes: [1, 2, 4, 3] }]);
});

test("a new drawing whose first save was not answered is saved from its row, once", async ({ page, empty }, info) => {
  await signIn(page, empty);
  await newDrawing(page);
  await editor(page).getByLabel("Title").fill("Train map");
  await box(page, 250);
  const through = await loseAnswer(page);
  await press(page, "Save");
  await expect(status(page)).toHaveText("Not saved yet · trying again");
  await editor(page).getByLabel("Title").fill("Tram map");
  await box(page, 450);
  await goAway(page);

  await page.goto(`${empty.url}/settings/server`);
  const signOut = page.getByRole("button", { name: "Sign out", exact: true }).first();
  await signOut.click();
  const question = page.getByRole("dialog", { name: "Sign out?" });
  await expect(question).toContainText("Not sent yet: 1 drawing.");
  await question.getByRole("button", { name: "Stay signed in" }).click();
  await page.goto(empty.url);
  const row = page.getByRole("button", { name: "Tram map, not saved" });
  await expect(row).toBeVisible();
  await page.screenshot({ path: info.outputPath("row.png") });
  await row.click();
  await expect(editor(page)).toContainText("You have changes that aren't saved.");
  through();
  await press(page, "Save them");
  await expect(status(page)).toHaveText("Saved · version 2");
  expect(await stored(empty)).toEqual([{ title: "Tram map", shapes: [1, 2] }]);
  await page.goto(empty.url);
  await expect(page.getByRole("link", { name: /^Tram map/ })).toHaveCount(1);
  await expect(row).toHaveCount(0);
  await page.goto(`${empty.url}/settings/server`);
  await signOut.click();
  await expect(page.getByLabel("Password")).toBeVisible();
  await expect(question).toHaveCount(0);
});

/** From now on the server has another build, and the file is gone, as after an update. */
async function update(page: Page, url: string, file?: string) {
  if (file) await page.route(file, (r) => r.fulfill({ status: 404 }));
  await page.route(`${url}/`, async (r) => {
    const response = await r.fetch();
    await r.fulfill({ response, body: (await response.text()).replace(/assets\/index-[^"]+\.js/, "assets/index-next.js") });
  });
}

test("after an update the drawing page itself offers the reload", async ({ page, empty }, info) => {
  await signIn(page, empty);
  // Typed words: the page doesn't reload by itself.
  await page.getByRole("searchbox").first().fill("plan");
  await page.getByRole("searchbox").first().fill("");
  await update(page, empty.url, "**/assets/DrawingEditor-*.js");
  await newDrawing(page);
  const message = editor(page).getByRole("alert");
  await expect(message).toContainText("Part of Cadenza needs a reload.");
  await expect(editor(page)).not.toContainText("Getting the drawing tools");
  await page.screenshot({ path: info.outputPath("reload-tools.png") });
  await page.unrouteAll();
  const loaded = page.waitForEvent("load");
  await message.getByRole("button", { name: "Reload" }).click();
  await loaded;
  await newDrawing(page);
  await box(page, 250);
});

test("a reload after an update keeps what was drawn", async ({ page, empty }, info) => {
  await signIn(page, empty);
  await newDrawing(page);
  await box(page, 250);
  await update(page, empty.url);
  // What Vite says of a part of the page that is gone.
  await page.evaluate(() => {
    const payload = new TypeError("Failed to fetch dynamically imported module: /assets/gone.js");
    window.dispatchEvent(Object.assign(new Event("vite:preloadError"), { payload }));
  });
  const message = editor(page).getByRole("alert");
  await expect(message).toContainText("Part of Cadenza needs a reload.");
  await page.screenshot({ path: info.outputPath("reload-board.png") });
  await page.unrouteAll();
  page.on("dialog", (d) => void d.accept());
  const loaded = page.waitForEvent("load");
  await message.getByRole("button", { name: "Reload" }).click();
  await loaded;
  await newDrawing(page);
  await press(page, "Save them");
  await expect(status(page)).toHaveText("Saved · version 1");
  expect(await stored(empty)).toEqual([{ title: "Untitled drawing", shapes: [1] }]);
});

test("a drawing in a note that isn't saved says so there and in the library", async ({ page, empty }, info) => {
  await signIn(page, empty);
  const client = api(empty);
  const scene = { type: "excalidraw", elements: [{ id: "box", type: "rectangle", x: 0, y: 0, width: 260, height: 130 }] };
  const files = await uploadFiles(client, [
    { name: "map.excalidraw", type: "application/octet-stream", data: new Blob([JSON.stringify(scene)]) },
  ]);
  const id = await makeCanvas(client, "Trip", "Station");
  const body = "The station.\n\n![Map](map.excalidraw)\n\nEnd.";
  await client.call("note-save", { params: { id }, body: { base_version: 1, body, files } });
  await page.goto(`${empty.url}/a/${id}`);
  await page.getByRole("button", { name: "Edit drawing: Map" }).click();
  await box(page, 250);
  await page.context().setOffline(true);
  await press(page, "Done");
  const mark = page.locator(".post-summary").getByText("Not saved yet");
  await expect(mark).toBeVisible();
  await page.screenshot({ path: info.outputPath("note.png") });
  await page.context().setOffline(false);
  await page.reload();
  await expect(mark).toBeVisible();
  await page.goto(empty.url);
  await expect(page.locator(`[data-row="${id}"]`)).toContainText("Not saved");
  await page.screenshot({ path: info.outputPath("library.png") });
  await page.goto(`${empty.url}/a/${id}`);
  await page.getByRole("button", { name: "Edit drawing: Map" }).click();
  await press(page, "Save them");
  await expect(status(page)).toHaveText(/Saved · version/);
  await press(page, "Done");
  await expect(page.getByRole("button", { name: "Edit drawing: Map" })).toBeVisible();
  await expect(mark).toBeHidden();
});
