import type { Browser, Page } from "@playwright/test";
import { canvasBody, canvasText, canvasTexts, canvasVersions, expectSaved, makeCanvas, writeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect, type Cadenza } from "../src/fixtures.ts";
import { Device } from "../src/together/device.ts";

// One canvas open in two browsers of the same person: each shows what the other writes, and no line of either is lost.

test.describe.configure({ timeout: 60_000 });

const line = (p: Page, text: string) => canvasText(p).locator(".cm-line").filter({ hasText: text });

/** Puts the caret at the end of the line that has `after`, and writes there. */
async function writeAfter(p: Page, after: string, text: string): Promise<void> {
  await line(p, after).click();
  await p.keyboard.press("End");
  await p.keyboard.insertText(text);
}

/** A canvas in two browsers, with no version yet or with one. */
async function two(browser: Browser, cadenza: Cadenza, text: string, kept: boolean) {
  const a = await Device.open(browser, cadenza, "laptop");
  const b = await Device.open(browser, cadenza, "phone");
  let path: string;
  if (kept) {
    const [title = "", ...body] = text.split("\n");
    path = `/a/${await makeCanvas(cadenza.owner.client, title, body.join("\n"))}/edit`;
    await a.page.goto(path);
  } else {
    await a.page.goto("/new");
    await writeCanvas(a.page, text);
    await expect.poll(() => a.page.url()).toContain("/new/");
    path = new URL(a.page.url()).pathname;
  }
  await b.page.goto(path);
  const last = text.split("\n").at(-1)!;
  for (const d of [a, b]) await expect(canvasText(d.page)).toContainText(last);
  return { a: a.page, b: b.page, id: path.split("/")[2]! };
}

/** Everything the server has of every canvas: the texts now, and the versions. */
const everything = async ({ owner: { client } }: Cadenza) => [...(await canvasTexts(client)), ...(await canvasVersions(client))].join("\n");

for (const kept of [false, true]) {
  const which = kept ? "a canvas with a version" : "a new canvas without a version";

  test(`${which}: each browser shows what the other writes, and the caret and Undo stay each one's own`, async ({ browser, cadenza }) => {
    const { a, b } = await two(browser, cadenza, "Shared\nalpha\nbeta\ngamma", kept);
    await writeAfter(a, "beta", " from a");
    await expect(line(b, "beta from a")).toBeVisible();
    await writeAfter(b, "gamma", " from b");
    await expect(line(a, "gamma from b")).toBeVisible();
    // Both carets are still where each wrote last: what is typed next lands there.
    await a.keyboard.insertText(" again");
    await expect(line(b, "beta from a again")).toBeVisible();
    await b.keyboard.insertText(" too");
    await expect(line(a, "gamma from b too")).toBeVisible();
    await a.keyboard.press("ControlOrMeta+z");
    await expect(line(b, "beta from a again")).toHaveCount(0);
    await expect(line(a, "gamma from b too")).toBeVisible();
    await expectSaved(a);
    await expectSaved(b);
  });

  test(`${which}: both write at once in different lines, and both have both`, async ({ browser, cadenza }) => {
    const { a, b } = await two(browser, cadenza, "At once\nalpha\nbeta\ngamma", kept);
    await Promise.all([writeAfter(a, "alpha", " from a"), writeAfter(b, "gamma", " from b")]);
    for (const p of [a, b]) {
      await expect(line(p, "alpha from a")).toBeVisible();
      await expect(line(p, "gamma from b")).toBeVisible();
      await expectSaved(p);
    }
  });

  test(`${which}: both write at once in the same line; both end with one text, and the other's words are kept`, async ({
    browser,
    cadenza,
  }) => {
    const { a, b } = await two(browser, cadenza, "Same line\nalpha", kept);
    for (let round = 1; round <= 3; round++) {
      // A merge can keep both unversioned lines: both tabs go on in the same complete line.
      const target = await line(a, "alpha").first().innerText();
      await Promise.all([writeAfter(a, target, ` a${round}`), writeAfter(b, target, ` b${round}`)]);
      await expect(async () => expect(await canvasText(a).innerText()).toBe(await canvasText(b).innerText())).toPass();
      for (const p of [a, b]) await expectSaved(p);
      for (const who of ["a", "b"]) await expect.poll(() => everything(cadenza)).toContain(`${who}${round}`);
    }
  });

  test(`${which}: one browser without a connection has everything once it is back, and so has the other`, async ({ browser, cadenza }) => {
    const { a, b } = await two(browser, cadenza, "Tunnel\nalpha\nbeta\ngamma", kept);
    await b.context().setOffline(true);
    await writeAfter(b, "gamma", " in the tunnel");
    await expect(b.getByRole("button", { name: "Not saved. Try again" })).toBeVisible();
    await writeAfter(a, "alpha", " outside");
    await expectSaved(a);
    await b.context().setOffline(false);
    for (const p of [a, b]) {
      await expect(line(p, "alpha outside")).toBeVisible({ timeout: 30_000 });
      await expect(line(p, "gamma in the tunnel")).toBeVisible({ timeout: 30_000 });
      await expectSaved(p);
    }
    // Nothing typed in the one that was away: it only has to catch up.
    await b.context().setOffline(true);
    await writeAfter(a, "beta", " meanwhile");
    await expectSaved(a);
    await b.context().setOffline(false);
    await expect(line(b, "beta meanwhile")).toBeVisible({ timeout: 30_000 });
  });

  test(`${which}: a tab that slept for an hour shows what was written meanwhile`, async ({ browser, cadenza }) => {
    const { a, b } = await two(browser, cadenza, "Asleep\nalpha\nbeta", kept);
    await b.clock.install();
    await b.reload();
    await expect(line(b, "beta")).toBeVisible();
    const look = (state: string) =>
      b.evaluate((s) => {
        Object.defineProperty(document, "visibilityState", { value: s, configurable: true });
        document.dispatchEvent(new Event("visibilitychange"));
      }, state);
    await look("hidden");
    await b.context().setOffline(true);
    await writeAfter(a, "alpha", " while it slept");
    await expectSaved(a);
    await b.clock.fastForward("01:00:00");
    await b.context().setOffline(false);
    await look("visible");
    // The page's clock is not the test's: it moves on until the page has caught up.
    await expect(async () => {
      await b.clock.runFor(1_000);
      expect(await line(b, "alpha while it slept").count()).toBe(1);
    }).toPass();
    await writeAfter(b, "beta", " awake");
    await b.clock.runFor(1_000);
    await expect(line(a, "beta awake")).toBeVisible();
  });
}

test("a new canvas deleted in one browser: the other says so, and what is typed there is not lost", async ({ browser, cadenza }) => {
  const { a, b } = await two(browser, cadenza, "Deleted\nalpha", false);
  await a.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(b.getByText(/was deleted somewhere else/)).toBeVisible();
  await writeAfter(b, "alpha", " goes on");
  await expect.poll(() => everything(cadenza)).toContain("alpha goes on");
  await expectSaved(b);
});

for (const how of ["deleted", "archived"] as const)
  test(`a canvas ${how} in one browser: what is typed in the other is not lost`, async ({ browser, cadenza }) => {
    const { client } = cadenza.owner;
    const { b, id } = await two(browser, cadenza, "Put away\nalpha", true);
    if (how === "deleted") {
      await client.call("artifact-delete", { params: { id } });
      await expect(b.getByText(/was deleted somewhere else/)).toBeVisible();
    }
    if (how === "archived") await client.call("thread-status", { params: { id }, body: { status: "archived" } });
    await writeAfter(b, "alpha", " goes on");
    await expect.poll(() => (how === "archived" ? canvasBody(client, id) : everything(cadenza))).toContain("alpha goes on");
    await expectSaved(b);
  });

test("an app from before notes writes into a new canvas that is open here", async ({ browser, cadenza }) => {
  const { client } = cadenza.owner;
  const { a, b, id } = await two(browser, cadenza, "Old tab\nalpha\nbeta", false);
  const d = await client.call("draft", { params: { id } });
  // As 0.3.6 saves: by revision, and nothing said about live.
  await client.call("draft-save", { body: { id, title: d.title, body: "alpha\nbeta from the old tab", files: [], revision: d.revision } });
  for (const p of [a, b]) await expect(line(p, "beta from the old tab")).toBeVisible();
  await writeAfter(a, "alpha", " from a");
  await expect(line(b, "alpha from a")).toBeVisible();
  await expect.poll(async () => (await client.call("draft", { params: { id } })).body).toBe("alpha from a\nbeta from the old tab");
});

test("an older tab publishes a new canvas that is open here: both go on in that one canvas", async ({ browser, cadenza }) => {
  const { client } = cadenza.owner;
  const { a, b, id } = await two(browser, cadenza, "Published\nalpha\nbeta", false);
  // As 0.3.6 publishes: the draft ends, and the canvas goes on without it.
  const { revision } = await client.call("draft", { params: { id } });
  const canvas = (await client.call("draft-publish", { params: { id }, query: { revision } })).artifact_id;
  for (const p of [a, b]) await expect.poll(() => new URL(p.url()).pathname).toBe(`/a/${canvas}/edit`);
  await writeAfter(a, "alpha", " from a");
  await expect(line(b, "alpha from a")).toBeVisible();
  await writeAfter(b, "beta", " from b");
  await expect(line(a, "beta from b")).toBeVisible();
  expect((await canvasBody(client, canvas)).trimEnd()).toBe("alpha from a\nbeta from b");
  expect((await client.call("library", {})).items).toHaveLength(1);
});

test("saved words that another browser's text replaced on this page are named", async ({ browser, cadenza }) => {
  const path = `/a/${await makeCanvas(cadenza.owner.client, "Same line", "alpha")}/edit`;
  const a = await Device.open(browser, cadenza, "laptop");
  const b = await Device.open(browser, cadenza, "phone");
  for (const d of [a, b]) {
    await d.page.goto(path);
    await expect(canvasText(d.page)).toContainText("alpha");
  }
  const write = async (d: Device, text: string) => {
    await canvasText(d.page).locator(".cm-line").filter({ hasText: "alpha" }).click();
    await d.page.keyboard.press("End");
    await d.page.keyboard.insertText(text);
  };
  await b.context.setOffline(true);
  await write(b, " from b");
  await write(a, " from a");
  await expectSaved(a.page);
  await b.context.setOffline(false);
  await expect(canvasText(a.page)).toContainText("alpha from b", { timeout: 30_000 });
  // Its words are only in a version now.
  await expect(canvasText(a.page)).not.toContainText("from a");
  await expect(a.page.getByRole("button", { name: /Show version/ })).toBeVisible();
});

test("a canvas deleted elsewhere no longer names agents that can read it", async ({ browser, cadenza }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Deleted", "alpha");
  const a = await Device.open(browser, cadenza, "laptop");
  await a.page.goto(`/a/${id}/edit`);
  const readers = a.page.getByText(/^(All your agents can read this|Agents see the title)$/);
  await expect(readers).toBeVisible();
  await client.call("artifact-delete", { params: { id } });
  await expect(a.page.getByText(/was deleted somewhere else/)).toBeVisible();
  await expect(readers).toHaveCount(0);
  await client.call("artifact-restore", { params: { id } });
  await expect(a.page.getByText(/was deleted somewhere else/)).toHaveCount(0);
  await expect(readers).toBeVisible();
});
