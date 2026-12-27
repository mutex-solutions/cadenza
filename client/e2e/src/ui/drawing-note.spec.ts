// A new drawing for a note on a bad connection: it waits in this browser, the note and the library say so, and it goes in once.
import { expect, type Page } from "@playwright/test";
import { createClient } from "@cadenza/app-transport";
import { canvasText, expectSaved } from "../canvas.ts";
import { sessionCookie } from "../owner.ts";
import { writingTest as test, type World } from "./world.ts";

test.use({ serviceWorkers: "block" });

const editor = (page: Page) => page.locator(".draw-page");
const status = (page: Page) => editor(page).locator(".draw-bar [role=status]");
const press = (page: Page, name: string) => editor(page).getByRole("button", { name, exact: true }).click();
const waiting = (page: Page) => page.getByRole("group", { name: "Drawing not saved" });
const uploads = "**/api/v1/uploads";
const api = ({ url, token }: World) => createClient({ baseUrl: url, token: () => token, showsAuthors: "always", showsDrawings: true });

async function signIn(page: Page, { url, token }: World) {
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.goto(url);
  await page.getByRole("button", { name: "Not now", exact: true }).click();
}

async function add(page: Page, what: string) {
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: what }).click();
}

async function drag(page: Page, x: number) {
  const canvas = editor(page).locator("canvas").last();
  await expect(canvas).toBeVisible();
  const at = (await canvas.boundingBox())!;
  await page.keyboard.press("r");
  await page.mouse.move(at.x + x, at.y + 200);
  await page.mouse.down();
  await page.mouse.move(at.x + x + 90, at.y + 260, { steps: 4 });
  await page.mouse.up();
}

/** A new note with two lines, and a box on the board of a new drawing for it. */
async function drawInNewNote(page: Page) {
  await add(page, "New note");
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+Home");
  await page.keyboard.insertText("Trip\nThe station.");
  await expectSaved(page);
  await page.getByRole("button", { name: "New drawing" }).click();
  await drag(page, 250);
  await expect(status(page)).toHaveText("Not saved yet");
}

/** The drawings each note holds, by its files and by its text. */
async function drawings(world: World) {
  const client = api(world);
  const { items } = await client.call("library", {});
  const notes = items.filter((i) => i.kind === "canvas").map((i) => i.id);
  return Promise.all(
    notes.map(async (id) => {
      const { body, files } = await client.call("note-text", { params: { id } });
      return [files.filter((f) => f.name.endsWith(".excalidraw")).length, body.split(".excalidraw)").length - 1];
    }),
  );
}

test("a new drawing whose Done met no connection waits in the note, also after a reload, and goes in with one press", async ({
  page,
  empty,
}, info) => {
  await signIn(page, empty);
  await drawInNewNote(page);
  await page.context().setOffline(true);
  await press(page, "Done");
  await expect(editor(page)).toHaveCount(0);
  await expect(waiting(page)).toBeVisible();
  await expect(page.locator(".cz-note-status")).toHaveText("Not saved yet");
  await page.screenshot({ path: info.outputPath("waits.png") });
  await page.context().setOffline(false);
  await page.reload();
  await expect(waiting(page)).toBeVisible();
  await waiting(page).getByRole("button", { name: "Put it in" }).dblclick();
  await expect(waiting(page)).toHaveCount(0);
  await expect(canvasText(page).getByRole("img", { name: "Drawing" })).toHaveCount(1);
  await expectSaved(page);
  await page.screenshot({ path: info.outputPath("in.png") });
  await page.getByRole("button", { name: /^‹ (Back|Library)$/ }).click();
  await expect(page.getByRole("link", { name: /^Trip/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /not saved/ })).toHaveCount(0);
  await expect.poll(() => drawings(empty)).toEqual([[1, 1]]);
});

test("the drawing is found again once the note was left and has another id", async ({ page, empty }, info) => {
  await signIn(page, empty);
  await drawInNewNote(page);
  await page.route(uploads, (r) => r.fulfill({ status: 502 }));
  await press(page, "Done");
  await expect(waiting(page)).toBeVisible();
  await page.unrouteAll();
  await page.getByRole("button", { name: /^‹ (Back|Library)$/ }).click();
  await expect(page.getByRole("link", { name: /^Trip/ })).toBeVisible();
  const row = page.getByRole("button", { name: "New drawing, not saved" });
  await expect(row).toBeVisible();
  await page.screenshot({ path: info.outputPath("library.png") });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: info.outputPath("library-390.png") });
  await page.getByRole("link", { name: /^Trip/ }).click();
  await expect(page.getByText("A drawing isn't in this note yet.")).toBeVisible();
  await page.screenshot({ path: info.outputPath("read-390.png") });
  await page.goBack();
  await row.click();
  await expect(page).toHaveURL(/\/a\/[^/]+\/edit$/);
  await expect(waiting(page)).toBeVisible();
  await page.screenshot({ path: info.outputPath("note-390.png") });
  await waiting(page).getByRole("button", { name: "Put it in" }).click();
  await expect(waiting(page)).toHaveCount(0);
  await expectSaved(page);
  await page.getByRole("button", { name: "‹ Back" }).click();
  await expect.poll(() => drawings(empty)).toEqual([[1, 1]]);
});

test("a drawing whose note never reached the server is opened from the library", async ({ page, empty }) => {
  await signIn(page, empty);
  await add(page, "New note");
  await page.getByRole("button", { name: "New drawing" }).click();
  await drag(page, 250);
  await page.context().setOffline(true);
  await press(page, "Done");
  await expect(waiting(page)).toBeVisible();
  await page.context().setOffline(false);
  await page.goto(empty.url);
  await page.getByRole("button", { name: "New drawing, not saved" }).click();
  await press(page, "Save them");
  await expect(status(page)).toHaveText("Saved · version 1");
  await page.goto(empty.url);
  await expect(page.getByRole("link", { name: /^New drawing/ })).toHaveCount(1);
  await expect(page.getByRole("button", { name: /not saved/ })).toHaveCount(0);
});

test("the drawing keys work on after a click on Save", async ({ page, empty }) => {
  await signIn(page, empty);
  await add(page, "New drawing");
  await drag(page, 250);
  await press(page, "Save");
  await expect(status(page)).toHaveText("Saved · version 1");
  await drag(page, 450);
  await expect(status(page)).toHaveText("Not saved yet");
  await press(page, "Save");
  await expect(status(page)).toHaveText("Saved · version 2");
});

test("a save that hangs says so after some seconds, and Done works", async ({ page, empty }, info) => {
  await signIn(page, empty);
  await add(page, "New drawing");
  await drag(page, 250);
  let answer = () => {};
  const hangs = new Promise<void>((go) => (answer = go));
  await page.route("**/api/v1/artifacts/drawings", async (r) => {
    await hangs;
    await r.continue();
  });
  await press(page, "Save");
  await expect(status(page)).toHaveText("Saving…");
  await expect(status(page)).toHaveText("Still saving. Kept on this device", { timeout: 9_000 });
  await page.screenshot({ path: info.outputPath("still-saving.png") });
  await press(page, "Done");
  await expect(editor(page)).toHaveCount(0);
  const row = page.getByRole("button", { name: "Untitled drawing, not saved" });
  await expect(row).toBeVisible();
  answer();
  await expect(row).toHaveCount(0);
  await expect(page.getByRole("link", { name: /^Untitled drawing/ })).toHaveCount(1);
  await expect(page).toHaveURL(`${empty.url}/`);
});

test("a drawing whose way into the note hangs waits there, and goes in once", async ({ page, empty }) => {
  await signIn(page, empty);
  await drawInNewNote(page);
  let answer = () => {};
  const hangs = new Promise<void>((go) => (answer = go));
  const sent = page.waitForRequest(uploads);
  await page.route(uploads, async (r) => {
    await hangs;
    await r.continue();
  });
  await press(page, "Done");
  await sent;
  await expect(status(page)).toHaveText("Still saving. Kept on this device", { timeout: 9_000 });
  await press(page, "Done");
  await expect(waiting(page)).toBeVisible();
  answer();
  await waiting(page).getByRole("button", { name: "Put it in" }).click();
  await expect(waiting(page)).toHaveCount(0);
  await expectSaved(page);
  await page.getByRole("button", { name: /^‹ (Back|Library)$/ }).click();
  await expect.poll(() => drawings(empty)).toEqual([[1, 1]]);
});
