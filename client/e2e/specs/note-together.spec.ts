import type { Page } from "@playwright/test";
import { canvasText, makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";
import { twoPeople, type TwoPeople } from "../src/two-people.ts";

// A note of Long's that Mai may edit, open in a browser of each: who writes meets the other's version at once, and
// whoever's line was replaced reads of it when they open the note next.

test.describe.configure({ timeout: 90_000 });
// What the pages send must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

const line = (p: Page, text: string) => canvasText(p).locator(".cm-line").filter({ hasText: text });
/** The strip with just this text before its buttons. */
const says = (p: Page, text: string, version = 2) =>
  p.getByRole("status").filter({ hasText: new RegExp(`^\\s*${text.replaceAll(".", "\\.")}\\s*Show version ${version}\\s*OK\\s*$`) });

async function writeAfter(p: Page, after: string, text: string): Promise<void> {
  await line(p, after).click();
  await p.keyboard.press("End");
  await p.keyboard.insertText(text);
}

async function open(p: Page, id: string): Promise<void> {
  await p.goto(`/a/${id}/edit`);
  await expect(canvasText(p)).toContainText("gamma");
}

/** Goes back to the page readers see; the last save goes out on the way. */
async function leave(p: Page): Promise<void> {
  await p.getByRole("button", { name: /Back/ }).click();
  await expect(canvasText(p)).toHaveCount(0);
}

async function note(two: TwoPeople, title: string): Promise<string> {
  const id = await makeCanvas(two.long.client, title, "alpha\n\nbeta\n\ngamma");
  await two.give(id);
  return id;
}

const versions = async ({ long }: TwoPeople, id: string) =>
  (await long.client.call("thread-view", { params: { id } })).posts.sort((a, b) => a.seq - b.seq).map((p) => p.summary ?? "");

test("a member who writes has the owner's new version before their own words go out", async ({ browser, cadenza }) => {
  const two = await twoPeople(browser, cadenza);
  const [long, mai] = [two.long.page, two.mai.page];
  const id = await note(two, "Meeting");
  await open(long, id);
  await open(mai, id);
  await writeAfter(mai, "alpha", " by Mai");
  await writeAfter(long, "gamma", " by Long");
  await leave(long);
  await expect(line(mai, "gamma by Long")).toBeVisible({ timeout: 10_000 });
  await expect(line(mai, "alpha by Mai")).toBeVisible();
  // Nothing of Mai's went out for it, and the caret is still where they write.
  expect(await versions(two, id)).toHaveLength(2);
  await mai.keyboard.insertText(" again");
  await expect(line(mai, "alpha by Mai again")).toBeVisible();
  await leave(mai);
  await expect.poll(async () => (await versions(two, id)).at(-1)).toBe("alpha by Mai again\n\nbeta\n\ngamma by Long");
});

test("who wrote the line that was replaced reads of it when they open the note next, once", async ({ browser, cadenza }) => {
  const two = await twoPeople(browser, cadenza);
  const [long, mai] = [two.long.page, two.mai.page];
  const id = await note(two, "Clash");
  await open(long, id);
  await open(mai, id);
  await writeAfter(mai, "alpha", " by Mai");
  await writeAfter(long, "alpha", " by Long");
  await leave(long);
  await expect(says(mai, "Long changed lines you were writing. Yours were kept.")).toBeVisible({ timeout: 10_000 });
  await expect(line(mai, "alpha by Mai")).toBeVisible();
  await leave(mai);
  await expect.poll(() => versions(two, id)).toHaveLength(3);
  const all = await versions(two, id);
  expect(all[1]).toContain("alpha by Long");
  expect(all[2]).toContain("alpha by Mai");

  await open(long, id);
  await expect(says(long, "Mai changed lines you were writing.")).toBeVisible();
  await long.getByRole("button", { name: "Show version 2" }).click();
  await expect(long.getByText("alpha by Long")).toBeVisible();
  for (const p of [long, mai]) {
    await open(p, id);
    await p.waitForLoadState("networkidle");
    await expect(p.getByText(/changed lines/)).toHaveCount(0);
  }
});

test("a save on leaving that met another's version is told when the note is opened next", async ({ browser, cadenza }) => {
  const two = await twoPeople(browser, cadenza);
  const [long, mai] = [two.long.page, two.mai.page];
  const id = await note(two, "On leaving");
  await open(long, id);
  await open(mai, id);
  // Mai's browser hears of nothing: no news and no reading until they are back.
  await mai.route(/\/api\/v1\/(threads|events|stream|live)/, (r) => (r.request().method() === "GET" ? r.abort() : r.fallback()));
  await mai.context().setOffline(true);
  await writeAfter(mai, "alpha", " by Mai");
  await writeAfter(long, "alpha", " by Long");
  await leave(long);
  await expect.poll(() => versions(two, id)).toHaveLength(2);
  await mai.unrouteAll();
  await leave(mai);
  await mai.context().setOffline(false);
  await expect.poll(() => versions(two, id), { timeout: 40_000 }).toHaveLength(3);
  await open(mai, id);
  await expect(says(mai, "Long changed lines you were writing. Yours were kept.")).toBeVisible();
  await expect(mai.getByRole("button", { name: "Show version 2" })).toBeVisible();
  await open(long, id);
  await expect(says(long, "Mai changed lines you were writing.")).toBeVisible();
});

test("who may no longer read the note is told nothing of it", async ({ browser, cadenza }) => {
  const two = await twoPeople(browser, cadenza);
  const [long, mai] = [two.long.page, two.mai.page];
  const id = await note(two, "Not shared any more");
  await open(mai, id);
  await writeAfter(mai, "alpha", " by Mai");
  await leave(mai);
  await expect.poll(() => versions(two, id)).toHaveLength(2);
  const { people } = await two.long.client.call("sharing", { params: { id } });
  const person = people.find((p) => p.person?.handle === "mai")!.person!.id;
  await two.long.client.call("share-person-set", { params: { id, person }, body: { removed: true } });
  await open(long, id);
  await writeAfter(long, "alpha by Mai", " and Long");
  await leave(long);
  await mai.goto(`/a/${id}/edit`);
  await mai.waitForLoadState("networkidle");
  await expect(mai.getByText(/and Long|changed lines/)).toHaveCount(0);
});
