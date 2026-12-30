// A drawing in a note that another device of the same person writes in: it waits on this device and goes in once, with one press.
import type { Browser, Page } from "@playwright/test";
import { createClient, uploadFiles } from "@cadenza/app-transport";
import { makeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect, type Cadenza } from "../src/fixtures.ts";
import { Device } from "../src/together/device.ts";

test.describe.configure({ timeout: 90_000 });

const scene = { type: "excalidraw", elements: [{ id: "box", type: "rectangle", x: 0, y: 0, width: 260, height: 130 }] };
const editor = (page: Page) => page.locator(".draw-page");
const press = (page: Page, name: string) => editor(page).getByRole("button", { name, exact: true }).click();
const waits = (page: Page) => page.getByText(/^Your drawing waits on this device/);
const putIn = (page: Page) => page.getByRole("button", { name: "Put it in" });

/** A note with a drawing; another device writes in it, loses its connection and is closed. */
async function busyNote(browser: Browser, cadenza: Cadenza) {
  const client = createClient({
    baseUrl: cadenza.server.url,
    token: () => cadenza.owner.token,
    showsAuthors: "always",
    showsDrawings: true,
  });
  const id = await makeCanvas(client, "Trip", "Station");
  const files = await uploadFiles(client, [
    { name: "map.excalidraw", type: "application/octet-stream", data: new Blob([JSON.stringify(scene)]) },
  ]);
  const body = "The station.\n\n![Map](map.excalidraw)\n\nMeet at the entrance.";
  await client.call("note-save", { params: { id }, body: { base_version: 1, body, files } });
  const other = await Device.open(browser, cadenza, "laptop");
  await other.edit(id);
  await other.write("Written on the train");
  await other.context.setOffline(true);
  await other.context.close();
  const note = async () => {
    const { version, body, files } = await client.call("note-text", { params: { id } });
    return { version, body, drawings: files.filter((f) => f.name === "map.excalidraw").map((f) => f.sha256) };
  };
  /** What the server does by itself once the text has rested for five minutes. */
  const rest = async () => {
    const { draft } = await client.call("thread-view", { params: { id } });
    const { revision } = await client.call("draft", { params: { id: draft!.id } });
    await client.call("draft-publish", { params: { id: draft!.id }, query: { revision, keep: true } });
  };
  /** Another device takes the drawing out of the text. */
  const takeOut = async () => {
    const { version } = await client.call("note-text", { params: { id } });
    await client.call("note-save", { params: { id }, body: { base_version: version, body: "The station.\n\nMeet here.", files: [] } });
  };
  return { id, note, rest, takeOut, first: files[0]!.sha256 };
}

async function draw(page: Page) {
  await page.getByRole("button", { name: "Edit drawing: Map" }).click();
  const canvas = editor(page).locator("canvas").last();
  await expect(canvas).toBeVisible();
  const at = (await canvas.boundingBox())!;
  // A click on the empty board gives it the keys.
  await canvas.click({ position: { x: at.width - 60, y: at.height - 160 } });
  await page.keyboard.press("r");
  await page.mouse.move(at.x + at.width - 160, at.y + 300);
  await page.mouse.down();
  await page.mouse.move(at.x + at.width - 70, at.y + 360, { steps: 4 });
  await page.mouse.up();
  await expect(editor(page).locator(".draw-bar [role=status]")).toHaveText("Not saved yet");
}

for (const [look, way] of [
  ["laptop", "Done"],
  ["phone", "Back"],
  ["laptop", "Escape"],
] as const)
  test(`${look}, ${way}: a drawing leaves a note that is written elsewhere, waits, and goes in with one press`, async ({
    browser,
    cadenza,
  }) => {
    const { id, note, rest, first } = await busyNote(browser, cadenza);
    const { page } = await Device.open(browser, cadenza, look);
    await page.goto(`/a/${id}`);
    await draw(page);
    if (way === "Escape") {
      await press(page, "Save");
      await expect(editor(page)).toContainText("Note in use elsewhere · kept on this device");
      await page.keyboard.press("Escape");
    } else await press(page, way);
    await expect(editor(page)).toHaveCount(0);
    await expect(waits(page)).toBeVisible();
    expect(await note()).toMatchObject({ version: 2, drawings: [first] });

    await page.reload();
    await expect(waits(page)).toBeVisible();
    // The preview can move the button between pointer down and pointer up.
    const map = page.locator(".post-summary img");
    await expect.poll(() => map.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
    await putIn(page).click();
    await expect(page.getByText(/still being edited somewhere else/)).toBeVisible();
    expect(await note()).toMatchObject({ version: 2, drawings: [first] });

    await rest();
    await expect(page.locator(".post-summary")).toContainText("Written on the train");
    await putIn(page).click();
    await expect(putIn(page)).toBeHidden();
    await expect(waits(page)).toBeHidden();
    const after = await note();
    expect(after).toMatchObject({ version: 4, drawings: [expect.any(String)] });
    expect(after.drawings).not.toEqual([first]);
    expect(after.body).toContain("Written on the train");
    const newest = page.getByRole("button", { name: /^Version 4/ }).or(page.getByRole("tab", { name: /^Version 4/ }));
    await expect(newest).toBeVisible();
    await page.reload();
    await expect(newest).toBeVisible();
    await expect(page.getByRole("button", { name: "Edit drawing: Map" })).toBeVisible();
    await expect(putIn(page)).toBeHidden();
  });

test("two tabs that put the same drawing in at once make one version", async ({ browser, cadenza }) => {
  const { id, note, rest, first } = await busyNote(browser, cadenza);
  const { page, context } = await Device.open(browser, cadenza, "laptop");
  await page.goto(`/a/${id}`);
  await draw(page);
  await press(page, "Done");
  await expect(waits(page)).toBeVisible();
  const second = await context.newPage();
  await second.goto(`/a/${id}`);
  await expect(waits(second)).toBeVisible();
  await rest();
  for (const p of [page, second]) await expect(p.locator(".post-summary")).toContainText("Written on the train");
  await Promise.all([putIn(page).click(), putIn(second).click()]);
  for (const p of [page, second]) await expect(putIn(p)).toBeHidden();
  const after = await note();
  expect(after).toMatchObject({ version: 4, drawings: [expect.any(String)] });
  expect(after.drawings).not.toEqual([first]);
});

test("a waiting drawing whose place was taken out of the note goes in at the cursor", async ({ browser, cadenza }, info) => {
  const { id, note, rest, takeOut } = await busyNote(browser, cadenza);
  const { page } = await Device.open(browser, cadenza, "laptop");
  await page.goto(`/a/${id}`);
  await draw(page);
  await press(page, "Done");
  await expect(waits(page)).toBeVisible();
  await rest();
  await takeOut();
  const line = page.getByText(/^A drawing you changed was taken out of this note/);
  await expect(line).toBeVisible();
  await page.screenshot({ path: info.outputPath("page.png") });
  await line.getByRole("link", { name: "Edit note" }).click();
  await expect(putIn(page)).toBeVisible();
  await page.screenshot({ path: info.outputPath("note.png") });
  await putIn(page).click();
  await expect(putIn(page)).toBeHidden();
  // Leaving the text makes its version.
  await page.getByRole("button", { name: "Back" }).click();
  await expect.poll(async () => (await note()).body).toContain(".excalidraw)");
  await expect(page.getByRole("button", { name: /^Edit drawing/ })).toBeVisible();
  await expect(line).toBeHidden();
});
