// Two devices of one person add a picture to one note while one of them has no connection: each picture stays in the note
// with its own bytes, and one that both have is there once.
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
