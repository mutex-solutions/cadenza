// Words typed in somebody else's artifact, by two people in two real browsers: what is promised about them is kept when
// the page goes away, when the owner writes too, and when the right to write ends.
import type { Page } from "@playwright/test";
import { canvasText, makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest } from "../src/fixtures.ts";
import { twoPeople, type TwoPeople } from "../src/two-people.ts";

const test = peopleTest.extend<{ people: TwoPeople }>({
  people: async ({ browser, cadenza }, use) => {
    const people = await twoPeople(browser, cadenza);
    try {
      await use(people);
    } finally {
      for (const { page } of [people.long, people.mai]) {
        await page.unrouteAll({ behavior: "wait" });
        await page.context().close();
      }
    }
  },
});

/** Set to a folder to keep pictures of what the person sees, at both widths. */
const pictures = process.env.CADENZA_E2E_PICTURES;
async function picture(page: Page, name: string): Promise<void> {
  if (!pictures) return;
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 800 });
    await page.screenshot({ path: `${pictures}/${name}-${width}.png` });
  }
}

const versions = async ({ long }: TwoPeople, id: string) =>
  (await long.client.call("thread-view", { params: { id } })).posts.map((p) => p.summary);
/** Types at the end of a note that is open in the editor. */
async function add(page: Page, words: string): Promise<void> {
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.insertText(words);
}
/** The note in the library, and above it the row for words that were refused. */
const row = (page: Page) => page.getByRole("link", { name: /^Trip, from Long, Note/ });
const notSaved = (page: Page) => page.getByRole("link", { name: "Trip, not saved" });
const kept = (page: Page) => page.evaluate(() => Object.keys(localStorage).filter((k) => k.includes("/note/")).length);
const setMai = async ({ long }: TwoPeople, id: string, body: { role: "view" | "edit" } | { removed: true }) => {
  const { people } = await long.client.call("sharing", { params: { id } });
  await long.client.call("share-person-set", { params: { id, person: people[0]!.person!.id }, body });
};
/** The library asks again when the network is back, without waiting for its next pause. */
const backOnline = (page: Page) => page.evaluate(() => window.dispatchEvent(new Event("online")));

for (const how of ["a reload", "another address"])
  test(`words typed just before ${how} go out and leave no row`, async ({ people }) => {
    const { long, mai, give } = people;
    const id = await makeCanvas(long.client, "Trip", "Two bags");
    await give(id);
    const { page } = mai;
    await page.goto(`/a/${id}/edit`);
    await add(page, " and one umbrella");
    await expect(page.getByText("Saved in this browser")).toBeVisible();
    if (how === "a reload") await page.reload();
    await page.goto("/");
    await expect.poll(() => versions(people, id)).toEqual(["Two bags", "Two bags and one umbrella"]);
    await expect.poll(() => kept(page)).toBe(0);
    await expect(row(page)).toBeVisible();
    await expect(notSaved(page)).toHaveCount(0);
    await picture(page, "1-library");
  });

test("words that wait for the owner go out after a reload, once the owner left", async ({ people }) => {
  const { long, mai, give } = people;
  const id = await makeCanvas(long.client, "Trip", "Two bags");
  await give(id);
  await long.page.goto(`/a/${id}/edit`);
  await add(long.page, "\n\nTen days");
  await expect(long.page.getByText("Saved", { exact: true })).toBeVisible();
  const { page } = mai;
  await page.goto(`/a/${id}/edit`);
  await add(page, " and one umbrella");
  await expect(page.getByText("Saved in this browser")).toBeVisible();
  await page.goto("/");
  await expect(row(page)).toBeVisible();
  await expect(notSaved(page)).toHaveCount(0);
  expect(await versions(people, id)).toEqual(["Two bags"]);
  await long.page.getByRole("button", { name: /Back/ }).click();
  // The owner's version comes first, and the words that waited may follow before anybody looks.
  await expect.poll(async () => (await versions(people, id))[1]).toBe("Two bags\n\nTen days");
  await expect
    .poll(async () => {
      await backOnline(page);
      return (await versions(people, id)).at(-1);
    })
    .toBe("Two bags and one umbrella\n\nTen days");
  expect(await versions(people, id)).toHaveLength(3);
  await expect.poll(() => kept(page)).toBe(0);
});

test("words that wait when the right ends stay in the browser and are never sent", async ({ people }) => {
  const { long, mai, give } = people;
  const id = await makeCanvas(long.client, "Trip", "Two bags");
  await give(id);
  await long.page.goto(`/a/${id}/edit`);
  await add(long.page, "\n\nTen days");
  await expect(long.page.getByText("Saved", { exact: true })).toBeVisible();
  const { page } = mai;
  await page.goto(`/a/${id}/edit`);
  await add(page, " and one umbrella");
  await expect(page.getByText("Saved in this browser")).toBeVisible();
  await page.goto("about:blank");
  await setMai(people, id, { role: "view" });
  await page.goto("/");
  await expect(notSaved(page)).toBeVisible();
  await setMai(people, id, { role: "edit" });
  await long.page.getByRole("button", { name: /Back/ }).click();
  await expect.poll(() => versions(people, id)).toEqual(["Two bags", "Two bags\n\nTen days"]);
  const passed = page.waitForResponse((r) => r.url().includes("/api/v1/library"));
  await page.reload();
  await passed;
  await backOnline(page);
  await expect(notSaved(page)).toBeVisible();
  expect(await versions(people, id)).toHaveLength(2);
  expect(await kept(page)).toBe(1);
});

for (const [what, change, says] of [
  ["Can view", { role: "view" }, "You can only view this. Long can let you edit it."],
  ["removed", { removed: true }, "Long no longer shares this with you."],
] as const)
  test(`somebody typing hears at once that they are ${what}, and keeps the words to copy`, async ({ people }) => {
    const { long, mai, give } = people;
    const id = await makeCanvas(long.client, "Trip", "Two bags");
    await give(id);
    const { page } = mai;
    await page.goto(`/a/${id}/edit`);
    await add(page, " and one umbrella");
    await expect(page.getByText("Saved in this browser")).toBeVisible();
    await setMai(people, id, change);
    // Far sooner than the save after a pause of 20 seconds would be refused.
    await expect(page.getByRole("alert")).toContainText(says, { timeout: 5_000 });
    await expect(page.getByText("you can edit")).toHaveCount(0);
    await expect(page.getByText("Not saved", { exact: true })).toBeVisible();
    await expect(canvasText(page)).not.toBeEditable();
    await expect(canvasText(page)).toContainText("Two bags and one umbrella");
    await expect(page.getByRole("button", { name: "Copy" })).toBeVisible();
    await picture(page, `2-${what.replace(" ", "-")}`);
    expect(await versions(people, id)).toEqual(["Two bags"]);
  });

for (const [what, change, says] of [
  ["Can view", { role: "view" }, "You can only view this now. Your text is still here to copy."],
  ["removed", { removed: true }, "This is no longer available. Your text is still here to copy."],
] as const)
  test(`a comment and an answer being written are offered to copy when they are ${what}`, async ({ people }) => {
    const { mai, post } = people;
    const id = await post("Webhook outage", [{ key: "tries", text: "How many tries?" }]);
    const { page } = mai;
    await page.goto(`/a/${id}`);
    await page.getByRole("textbox", { name: "Your answer" }).fill("Three, then stop");
    await page.getByRole("heading", { level: 1 }).first().click();
    await page.keyboard.press("c");
    const comment = page.getByRole("dialog", { name: "Comment" });
    await comment.getByRole("textbox").fill("Too long for a phone");
    await setMai(people, id, change);
    await expect(comment).toHaveCount(0);
    const written = page.getByRole("textbox", { name: "What you wrote" });
    await expect(written).toHaveCount(2);
    await expect(written.nth(0)).toHaveValue("Three, then stop");
    await expect(written.nth(1)).toHaveValue("Too long for a phone");
    await expect(page.getByText(says)).toHaveCount(2);
    await picture(page, `3-${what.replace(" ", "-")}`);
    await page.getByRole("button", { name: "Discard" }).nth(1).click();
    await expect(written).toHaveCount(1);
  });
