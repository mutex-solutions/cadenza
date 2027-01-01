// Two devices of one person add a picture to one note while one of them has no connection: each picture stays in the note
// with its own bytes, and one that both have is there once. Where both replace a picture of the note, the device that comes
// back wins, and it says which version has the other one. Where one takes it out that the other replaced, it stays.
import type { Client } from "@cadenza/app-transport";
import { canvasText, expectSaved, makeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect, type Cadenza } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";
import { Device } from "../src/together/device.ts";

test.describe.configure({ timeout: 90_000 });
// Draft saves must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

const png = (name: string, width: number) => ({ name, mimeType: "image/png", buffer: greyPng(width, 10) });

/** Chooses a picture for the end of the note, as a person does. */
async function addAtEnd({ page }: Device, picture: ReturnType<typeof png>): Promise<void> {
  await canvasText(page).focus();
  await page.keyboard.press("ControlOrMeta+End");
  await page.getByLabel("Choose pictures").setInputFiles(picture);
}

/** Writes at the start of the first line under the title. */
async function writeFirst({ page }: Device, text: string): Promise<void> {
  await canvasText(page).locator(".cm-line").filter({ hasText: "alpha" }).click();
  await page.keyboard.press("Home");
  await page.keyboard.insertText(text);
}

const drawnIn = ({ page }: Device) => page.locator(".cz-note-text img.md-picture");
const widths = (d: Device) => drawnIn(d).evaluateAll((all) => all.map((img) => (img as HTMLImageElement).naturalWidth).sort());

/** The pictures the note's text has, in its lines' order: the name and the size of the bytes the server has for it. */
async function onServer({ owner, server }: Cadenza, client: Client, id: string) {
  const { draft } = await client.call("thread-view", { params: { id } });
  const { body, files } = await client.call("draft", { params: { id: draft!.id } });
  const names = [...body.matchAll(/!\[[^\]]*\]\(([^)]+)\)/g)].map((m) => m[1] ?? "");
  const lines = await Promise.all(
    names.map(async (name) => {
      const file = files.find((f) => f.name === name);
      if (!file) return { name, bytes: 0 };
      const { url } = await owner.client.call("file-url", { params: { sha256: file.sha256 }, query: { name: file.name } });
      return { name, bytes: (await (await fetch(new URL(url, server.url))).arrayBuffer()).byteLength, size: file.size, sha: file.sha256 };
    }),
  );
  return { lines, files };
}

for (const [what, here, there, count] of [
  ["one name and other bytes", png("photo.png", 21), png("photo.png", 34), 2],
  ["one name and the same bytes", png("photo.png", 21), png("photo.png", 21), 1],
  ["two names", png("harbour.png", 21), png("market.png", 34), 2],
] as const) {
  test(`pictures of ${what} at the end, the first device's save got no answer`, async ({ browser, cadenza }) => {
    const { client } = cadenza.owner;
    const id = await makeCanvas(client, "Trip", "alpha\n\ndelta");
    const a = await Device.open(browser, cadenza, "laptop");
    const b = await Device.open(browser, cadenza, "laptop");
    try {
      for (const d of [a, b]) {
        await d.page.goto(`/a/${id}/edit`);
        await expect(canvasText(d.page)).toContainText("delta");
      }
      // The picture goes up and the save with it gets no answer; then there is no connection.
      const tried = a.page.waitForRequest((r) => r.url().endsWith("/api/v1/drafts") && !!r.postData()?.includes("]("));
      await a.page.route("**/api/v1/drafts", (r) => (r.request().method() === "POST" ? r.abort() : r.fallback()));
      await addAtEnd(a, here);
      await tried;
      await a.context.setOffline(true);
      await a.page.unroute("**/api/v1/drafts");
      await addAtEnd(b, there);
      await expect(drawnIn(b)).toHaveCount(1);
      await expectSaved(b.page);
      await a.context.setOffline(false);

      for (const d of [a, b]) await expect(drawnIn(d)).toHaveCount(count, { timeout: 30_000 });
      for (const d of [a, b]) await expectSaved(d.page);
      await expect.poll(async () => (await onServer(cadenza, client, id)).lines.length).toBe(count);
      const { lines, files } = await onServer(cadenza, client, id);
      expect(files).toHaveLength(count);
      expect(new Set(lines.map((l) => l.sha)).size).toBe(count);
      for (const l of lines) expect(l.bytes, l.name).toBe(l.size);
      for (const d of [a, b]) {
        await expect.poll(() => widths(d)).toEqual(count === 2 ? [21, 34] : [21]);
        await expect(d.page.getByText("Also changed on another device")).toHaveCount(0);
      }
    } finally {
      await a.context.close();
      await b.context.close();
    }
  });
}

/** Takes the picture at the end of the note out. */
async function takeOut({ page }: Device, status: string): Promise<void> {
  await canvasText(page).focus();
  await page.keyboard.press("ControlOrMeta+End");
  // The picture's line and the empty one after it.
  await page.keyboard.press("Shift+ArrowUp");
  await page.keyboard.press("Shift+Home");
  await page.keyboard.press("Backspace");
  await expect(canvasText(page)).not.toContainText("photo");
  await expect(page.getByText(status, { exact: true })).toBeVisible();
}

/**
 * Takes it out and puts another in its place. While a page is open its Undo may bring the old one back, so the new one has
 * the same name only once the page was opened again.
 */
async function replaceAtEnd(d: Device, width: number, status: string): Promise<void> {
  const { page } = d;
  await takeOut(d, status);
  await page.reload();
  await expect(canvasText(page)).toContainText("alpha");
  await expect(drawnIn(d)).toHaveCount(0);
  await addAtEnd(d, png("photo.png", width));
}

for (const [what, here, there, wins, said] of [
  ["both devices replaced", 21, 34, 21, true],
  ["both devices replaced with the same bytes", 21, 21, 21, false],
  ["only the device that comes back replaced", 21, undefined, 21, false],
  ["only the other device replaced", undefined, 34, 34, false],
  ["the device that comes back took out and the other replaced", "out", 34, 34, true],
  ["the device that comes back replaced and the other took out", 21, "out", 21, true],
] as const) {
  test(`a picture of the note that ${what}: ${said ? "the strip leads to the other one" : "nothing is said"}`, async ({
    browser,
    cadenza,
  }) => {
    const { client } = cadenza.owner;
    const id = await makeCanvas(client, "Trip", "alpha");
    const a = await Device.open(browser, cadenza, "laptop");
    const b = await Device.open(browser, cadenza, "laptop");
    const strip = (d: Device) => d.page.getByText("Also changed on another device.");
    try {
      for (const d of [b, a]) {
        await d.page.goto(`/a/${id}/edit`);
        await expect(canvasText(d.page)).toContainText("alpha");
        if (d === b) await addAtEnd(b, png("photo.png", 55));
        await expect.poll(() => widths(d)).toEqual([55]);
        await expectSaved(d.page);
      }
      const [{ name } = { name: "" }] = (await onServer(cadenza, client, id)).lines;
      // The new picture goes up, and no save with it arrives; then there is no connection.
      await a.page.route("**/api/v1/drafts", (r) => (r.request().method() === "POST" ? r.abort() : r.fallback()));
      const tried = a.page.waitForRequest(
        (r) => r.url().endsWith("/api/v1/drafts") && (here === "out" || !!r.postData()?.includes(here ? `](${name})` : "from a")),
      );
      if (here === "out") await takeOut(a, "Not saved. Try again");
      else if (here) await replaceAtEnd(a, here, "Not saved. Try again");
      else await writeFirst(a, "from a ");
      await tried;
      await a.context.setOffline(true);
      await a.page.unroute("**/api/v1/drafts");
      if (there === "out") {
        // Other words too: a text that the first device tried to save itself is taken for its own save.
        await writeFirst(b, "from b ");
        await takeOut(b, "Saved");
      } else if (there) await replaceAtEnd(b, there, "Saved");
      else await writeFirst(b, "from b ");
      // A new picture is drawn once the server has it.
      await expect.poll(() => widths(b)).toEqual(there === "out" ? [] : [there ?? 55]);
      await expectSaved(b.page);
      await a.context.setOffline(false);

      for (const d of [a, b]) {
        await expect.poll(() => widths(d), { timeout: 30_000 }).toEqual([wins]);
        await expectSaved(d.page);
      }
      await expect.poll(async () => (await onServer(cadenza, client, id)).lines.map((l) => l.name)).toEqual([name]);
      if (!here) await expect(canvasText(b.page)).toContainText("from a");
      if (!there || there === "out") await expect(canvasText(a.page)).toContainText("from b");
      if (!said) {
        for (const d of [a, b]) await expect(strip(d)).toHaveCount(0);
        return;
      }
      await expect(strip(a)).toBeVisible();
      if (there === "out") return;
      await a.page.getByRole("button", { name: /^Show version \d+$/ }).click();
      await expect
        .poll(() => a.page.locator("img").evaluateAll((all) => all.map((img) => (img as HTMLImageElement).naturalWidth)))
        .toContain(there);
    } finally {
      await a.context.close();
      await b.context.close();
    }
  });
}
