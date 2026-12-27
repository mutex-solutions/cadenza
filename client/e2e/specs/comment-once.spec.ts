import { expect, test, type Page } from "@playwright/test";
import { alone, Profile, type Alone } from "../src/profile.ts";

// A comment whose answer got lost, sent again: from another tab, after closing the browser, after it was changed or
// taken back. The agent gets it once.
test.setTimeout(90_000);

let a: Alone;
let open: Profile[] = [];
test.beforeEach(async () => {
  a = await alone();
  open = [];
});
test.afterEach(async () => {
  for (const p of open) await p.close();
  await a.server.stop();
});
async function browser(look = { width: 1440, dark: false }): Promise<Profile> {
  const p = await Profile.create(a.server.url, a.owner.token, look);
  open.push(p);
  return p;
}
const dialog = (p: Page) => p.getByRole("dialog");
const box = (p: Page) => dialog(p).getByRole("textbox");
/** The comment's own Send: the question under the dialog has one too. */
const add = (p: Page) => dialog(p).getByRole("button", { name: "Send", exact: true });
const artifact = async (b: Profile, thread: string) => {
  const page = await b.tab(`/a/${thread}`);
  await page.getByRole("region", { name: / asks: / }).waitFor();
  return page;
};
const write = async (page: Page, text?: string) => {
  await page.keyboard.press("c");
  await expect(box(page)).toBeVisible();
  if (text !== undefined) await box(page).fill(text);
};
/** The page can't read the artifact again, so it doesn't hear that the comment arrived. */
const deaf = (page: Page) => page.route("**/api/v1/threads/**", (r) => (r.request().method() === "GET" ? r.abort() : r.continue()));
/** Sends a comment that reaches the server, and whose answer doesn't reach the page. */
const lose = async (page: Page) => {
  await deaf(page);
  await page.route(
    "**/api/v1/replies",
    async (r) => {
      await r.fetch();
      await r.abort();
    },
    { times: 1 },
  );
  await add(page).click();
  await expect(dialog(page).getByRole("alert")).toBeVisible();
};
const again = async (page: Page) => {
  await add(page).click();
  await expect(dialog(page)).toBeHidden();
};
const texts = async (thread: string) => (await a.owner.client.call("thread-view", { params: { id: thread } })).replies.map((r) => r.text);

test("changed is another comment, changed back it is the same", async () => {
  const q = await a.ask(a.claude, "Queue", "When?");
  const page = await artifact(await browser({ width: 390, dark: true }), q.thread);
  await write(page, "Shorter");
  await lose(page);
  await box(page).fill("Longer");
  await box(page).fill("Shorter");
  await again(page);
  expect(await texts(q.thread)).toEqual(["Shorter"]);
  await write(page, "Shorter");
  await again(page);
  expect(await texts(q.thread)).toEqual(["Shorter", "Shorter"]);
});

test("sent again from another tab that had the same words open", async () => {
  const q = await a.ask(a.claude, "Queue", "When?");
  const b = await browser();
  const one = await artifact(b, q.thread);
  await write(one, "Same words, two tabs");
  const two = await artifact(b, q.thread);
  await write(two);
  await expect(box(two)).toHaveValue("Same words, two tabs");
  await deaf(two);
  await lose(one);
  await again(two);
  expect(await texts(q.thread)).toEqual(["Same words, two tabs"]);
  const inbox = (await a.machine.run(a.claude, ["inbox"])).stdout;
  expect(inbox.split("Same words, two tabs")).toHaveLength(2);
});

test("taken back on another device: the page says so, keeps the words, and sends them as a new one", async () => {
  const q = await a.ask(a.claude, "Queue", "When?");
  const page = await artifact(await browser(), q.thread);
  await write(page, "Taken back");
  await lose(page);
  const { replies } = await a.owner.client.call("thread-view", { params: { id: q.thread } });
  await a.owner.client.call("reply-take-back", { params: { id: replies[0]!.id } });
  await add(page).click();
  await expect(dialog(page).getByRole("alert")).toContainText("You took this comment back");
  await expect(page.getByText("Comment added")).toBeHidden();
  await expect(box(page)).toHaveValue("Taken back");
  expect(await texts(q.thread)).toEqual([]);
  await again(page);
  expect(await texts(q.thread)).toEqual(["Taken back"]);
});
