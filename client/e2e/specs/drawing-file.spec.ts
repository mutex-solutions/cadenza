// A drawing nobody has looked at has no picture yet: a browser draws it. It still leaves and arrives as a drawing.
import type { Page } from "@playwright/test";
import { Machine } from "../src/agent.ts";
import type { App } from "../src/app.ts";
import { expect, peopleTest, test } from "../src/fixtures.ts";
import { sessionCookie, type Owner } from "../src/owner.ts";
import { sessions } from "../src/scenario.ts";
import { twoPeople } from "../src/two-people.ts";

// Let page.route see the requests it holds back.
test.use({ serviceWorkers: "block" });

const scene = JSON.stringify({
  type: "excalidraw",
  elements: [{ type: "text", id: "label", text: "Checkout", x: 20, y: 30, width: 100, height: 40, fontSize: 20, fontFamily: 6 }],
});

type File = { name: string; mimeType: string; buffer: Buffer };

/** The artifact as a .cadenza file, by the call the Export dialog makes. */
async function exported({ client }: Owner, url: string, id: string): Promise<File> {
  const out = await client.call("artifact-export", { params: { id }, body: { sender_name: "Mai Tran" } });
  const res = await fetch(new URL(out.url, url));
  expect(res.ok).toBe(true);
  return { name: out.file.name, mimeType: "application/octet-stream", buffer: Buffer.from(await res.arrayBuffer()) };
}

/** Opens a file in the web app at url and returns the new artifact's id. */
async function openFile(page: Page, url: string, file: File): Promise<string> {
  await page.goto(url);
  await page.getByRole("button", { name: "Add a note or files" }).click();
  await page.getByRole("menuitem", { name: "Open a .cadenza file" }).click();
  const sheet = page.getByRole("dialog", { name: "Open a .cadenza file" });
  const chooser = page.waitForEvent("filechooser");
  await sheet.getByText("Choose a file").click();
  await (await chooser).setFiles(file);
  await sheet.getByRole("button", { name: "Open it" }).click();
  await expect(page.getByText(/From a file · Mai Tran · read-only/)).toBeVisible();
  return /\/a\/([^/?#]+)/.exec(page.url())![1]!;
}

async function showsDrawing(page: Page) {
  const image = page.locator(".cz-pick-area img");
  await expect(image).toHaveCount(1);
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  await expect(page.locator(".cz-art")).not.toContainText("flow.excalidraw");
}

const filesOf = async ({ client }: Pick<Owner, "client">, id: string) =>
  (await client.call("thread-view", { params: { id } })).posts.at(-1)!.attachments.map((a) => a.file!.name);

async function postDrawing(app: App): Promise<string> {
  const file = await app.agentMachine("s1").file(sessions.s1, "flow.excalidraw", scene);
  return (await app.agent("s1").json<{ thread: string }>(["post", file, "--title", "Flow"])).thread;
}

test("a drawing exported before anybody saw it opens elsewhere as a drawing, and comes back with its picture", async ({
  app,
  page,
  cadenza,
  browser,
}) => {
  test.setTimeout(60_000);
  const { owner: far, server } = cadenza.seed.host!;
  // Without an @name the web app there would ask for one first.
  await far.client.call("people-set", { body: { handle: "mai", name: "Mai Tran" } });
  const id = await postDrawing(app);
  const file = await exported(cadenza.owner, cadenza.server.url, id);
  expect(await filesOf(cadenza.owner, id)).toEqual(["flow.excalidraw"]);

  const context = await browser.newContext({ baseURL: server.url, viewport: { width: 1280, height: 800 } });
  try {
    await context.addCookies([{ name: sessionCookie, value: far.token, url: server.url }]);
    const there = await context.newPage();
    const kept = there.waitForResponse((r) => r.url().endsWith("/drawing/pictures"));
    const opened = await openFile(there, server.url, file);
    await showsDrawing(there);
    expect((await kept).ok()).toBe(true);
    expect(await filesOf(far, opened)).toHaveLength(2);
    await there.reload();
    await showsDrawing(there);

    // Edited, it is a drawing of its own: the opened one stays as it came.
    await there.getByRole("button", { name: "Edit as drawing" }).click();
    const editor = there.getByRole("dialog", { name: "Drawing" });
    await expect(editor.locator("canvas").first()).toBeVisible();
    await expect(editor.getByRole("textbox", { name: "Title" })).toHaveValue("Flow (drawing)");
    await editor.getByRole("button", { name: "Save" }).click();
    await expect(editor.getByRole("status").first()).toContainText("Saved · version 1");

    const back = await openFile(page, cadenza.server.url, await exported(far, server.url, opened));
    expect(await filesOf(cadenza.owner, back)).toHaveLength(2);
    await showsDrawing(page);
  } finally {
    await context.close();
  }
});

/** Holds the drawing's picture back on its way to the server until release is called. */
async function holdPicture(page: Page) {
  let release!: () => void;
  const until = new Promise<void>((resolve) => (release = resolve));
  let asked!: () => void;
  const drawn = new Promise<void>((resolve) => (asked = resolve));
  await page.route("**/drawing/pictures", async (route) => {
    asked();
    await until;
    await route.continue();
  });
  return { drawn, release };
}

test("exporting on the web takes the picture along that is still on its way", async ({ app, page, cadenza }) => {
  const id = await postDrawing(app);
  const picture = await holdPicture(page);
  await page.goto(`/a/${id}`);
  await picture.drawn;
  await app.moreMenu("Export as a file");
  const answer = page.waitForResponse((r) => r.url().endsWith(`/artifacts/${id}/export`));
  const save = app.dialog("Export as a file").getByRole("button", { name: "Save file" });
  await save.click();
  await expect(save).toBeDisabled();
  picture.release();
  const { url } = (await (await answer).json()) as { url: string };
  const file = Buffer.from(await (await fetch(new URL(url, cadenza.server.url))).arrayBuffer());
  expect(file.includes("This file has no picture of the drawing")).toBe(false);
  const { client } = cadenza.owner;
  expect((await client.call("thread-view", { params: { id } })).posts[0]!.attachments).toHaveLength(2);
});

peopleTest("a copy sent at once shows the drawing's picture", async ({ browser, cadenza }) => {
  const { long, mai } = await twoPeople(browser, cadenza);
  const machine = await Machine.pair(cadenza.server.url, long, "vm-05", cadenza.server.dir);
  const session = { agent: "codex", id: "drawing-copy", repo: "shop-web" };
  const file = await machine.file(session, "flow.excalidraw", scene);
  const { thread } = await machine.json<{ thread: string }>(session, ["post", file, "--title", "Flow"]);
  const { page } = long;
  const picture = await holdPicture(page);
  await page.goto(`/a/${thread}`);
  await picture.drawn;
  await page.locator("#main").getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: /^Share/ }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("radio", { name: "Send a copy" }).click();
  await dialog.getByRole("combobox", { name: "Email or @name" }).fill("@mai,");
  let sent = false;
  page.on("request", (r) => (sent ||= r.url().endsWith(`/artifacts/${thread}/send`)));
  await dialog.getByRole("button", { name: "Send", exact: true }).click();
  await expect(dialog.getByRole("button", { name: "Sending…" })).toBeVisible();
  // A send that doesn't wait is out before the server answers this.
  await page.evaluate(() => fetch("/api/v1/version", { cache: "no-store" }).then((r) => r.text()));
  expect(sent).toBe(false);
  picture.release();
  await expect(dialog.getByRole("button", { name: /^Copies sent/ })).toBeVisible();
  const { items } = await mai.client.call("shared", {});
  expect(items).toHaveLength(1);
  const copy = await mai.client.call("shared-decide", { params: { id: items[0]!.id }, body: { decision: "always" } });
  await mai.page.goto(copy.link!);
  const image = mai.page.locator("main img").first();
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  await expect(mai.page.locator("main")).not.toContainText("isn't here yet");
});
