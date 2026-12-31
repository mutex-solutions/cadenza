import type { Page } from "@playwright/test";
import { canvasText, makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";
import { twoPeople, type TwoPeople } from "../src/two-people.ts";

// A note of Long's that Mai may edit, open in a browser of each: who writes meets the other's version at once.

test.describe.configure({ timeout: 90_000 });
// What the pages send must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

const line = (p: Page, text: string) => canvasText(p).locator(".cm-line").filter({ hasText: text });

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
