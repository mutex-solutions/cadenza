import { expect, test, type Page, type Route } from "@playwright/test";
import type { Session } from "../src/agent.ts";
import { alone, Profile, type Alone } from "../src/profile.ts";
import { axeProblems } from "../src/ui/axe.ts";

// Files attached to an answer in a real browser: dropped, pasted and picked, followed while they go up, and got by the agent.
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

async function artifact(look: { width: number; dark: boolean }) {
  const q = await a.ask(a.claude, "Queue", "When?");
  const b = await Profile.create(a.server.url, a.owner.token, look);
  open.push(b);
  const page = await b.tab(`/a/${q.thread}`);
  const card = page.getByRole("region", { name: /asks$/ });
  await card.getByRole("button", { name: "Attach" }).waitFor();
  return { q, page, card };
}
const text = (name: string, body = name) => ({ name, mimeType: "text/plain", buffer: Buffer.from(body) });

/** Sends a file to the page as the browser does for a paste or a drop. */
const give = (page: Page, how: "paste" | "drop", name: string) =>
  page
    .getByRole("region", { name: /asks$/ })
    .getByRole("textbox")
    .evaluate(
      (box, [kind, file]) => {
        const data = new DataTransfer();
        data.items.add(new File([file!], file!, { type: "text/plain" }));
        const how = { bubbles: true, cancelable: true };
        const e =
          kind === "paste"
            ? new ClipboardEvent("paste", { ...how, clipboardData: data })
            : new DragEvent("drop", { ...how, dataTransfer: data });
        box.dispatchEvent(e);
      },
      [how, name],
    );

test("dropped, pasted and picked files go with the answer, and the agent gets each once", async () => {
  const { q, page, card } = await artifact({ width: 1280, dark: false });
  await give(page, "drop", "dropped.txt");
  await give(page, "paste", "pasted.txt");
  await card.locator('input[type="file"]').setInputFiles([text("picked.txt"), text(".env")]);
  await expect(card.getByRole("listitem")).toHaveCount(3);
  await expect(card.getByText(/· ready$/)).toHaveCount(3);
  await expect(card.getByRole("alert")).toContainText(".env");
  // Dropped on the card they are attached, not uploaded as an artifact.
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(await axeProblems(page)).toEqual([]);
  await card.getByRole("textbox").fill("See these");
  await card.getByRole("button", { name: /^Send/ }).click();
  await expect(page.getByText(/^Sent to/)).toBeVisible();
  const { replies } = await a.owner.client.call("thread-view", { params: { id: q.thread } });
  expect(replies.map((r) => r.files?.map((f) => f.name))).toEqual([["dropped.txt", "pasted.txt", "picked.txt"]]);
  // Only the agent that asked gets them, and once.
  const names = async (session: Session) => {
    const { items = [] } = await a.machine.json<{ items?: { files?: { name: string }[] }[] }>(session, ["inbox"]);
    return items.flatMap((i) => (i.files ?? []).map((f) => f.name));
  };
  expect(await names(a.codex)).toEqual([]);
  expect(await names(a.claude)).toEqual(["dropped.txt", "pasted.txt", "picked.txt"]);
  expect(await names(a.claude)).toEqual([]);
  // They are named on the answer, to open again.
  await expect(page.getByRole("button", { name: "picked.txt" })).toBeVisible();
});

test("on a narrow dark screen Send waits for a file that goes up, and the keyboard takes it off again", async () => {
  const { page, card } = await artifact({ width: 390, dark: true });
  let held: Route | undefined;
  await page.route(
    (url) => !url.pathname.startsWith("/api/v1/uploads"),
    (r) => (r.request().method() === "PUT" ? void (held = r) : r.fallback()),
  );
  await card.getByRole("textbox").fill("See this");
  await card.locator('input[type="file"]').setInputFiles(text("a-very-long-name-".repeat(8) + ".txt"));
  await expect(card.getByRole("button", { name: /^Send · 1 file still going up/ })).toBeDisabled();
  await expect(card.getByRole("progressbar")).toBeVisible();
  await expect.poll(() => !!held).toBe(true);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await held!.continue();
  await expect(card.getByText(/· ready$/)).toBeVisible();
  await expect(card.getByRole("button", { name: /^Send/ })).toBeEnabled();
  await card.getByRole("button", { name: /^Remove a-very/ }).focus();
  await page.keyboard.press("Enter");
  await expect(card.getByRole("button", { name: "Attach" })).toBeFocused();
  await expect(card.getByRole("listitem")).toHaveCount(0);
});

test("the files of a sent answer stand apart, each with its own room", async () => {
  const { page, card } = await artifact({ width: 1280, dark: false });
  await card.locator('input[type="file"]').setInputFiles([text("one.txt"), text("two.txt")]);
  await card.getByRole("textbox").fill("See these");
  await expect(card.getByText(/· ready$/)).toHaveCount(2);
  await card.getByRole("button", { name: /^Send/ }).click();
  await expect(page.getByText(/^Sent to/)).toBeVisible();
  await expect(page.getByRole("button", { name: "two.txt", exact: true })).toBeVisible();
  const one = await page.getByRole("button", { name: "one.txt", exact: true }).boundingBox();
  const two = await page.getByRole("button", { name: "two.txt", exact: true }).boundingBox();
  const beside = two!.x - (one!.x + one!.width);
  const below = two!.y - (one!.y + one!.height);
  expect(Math.max(beside, below)).toBeGreaterThanOrEqual(4);
});

test("a comment with a file whose answer got lost is there once, also when it is sent again", async () => {
  const { q, page } = await artifact({ width: 1280, dark: false });
  await page.keyboard.press("c");
  const dialog = page.getByRole("dialog", { name: "Comment" });
  await dialog.locator('input[type="file"]').setInputFiles(text("shot.txt"));
  await expect(dialog.getByText(/· ready$/)).toBeVisible();
  await dialog.getByRole("textbox").fill("Look here");
  let lost = false;
  await page.route("**/api/v1/replies", async (r) => {
    if (lost) return r.fallback();
    lost = true;
    await r.fetch();
    await r.abort();
  });
  const add = dialog.getByRole("button", { name: "Add comment" });
  await add.click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  // The artifact shows that it arrived.
  await expect(page.locator(".reply").getByText("Look here")).toHaveCount(1);
  if (await add.isEnabled()) await add.click();
  await expect(dialog).toBeHidden();
  const { replies } = await a.owner.client.call("thread-view", { params: { id: q.thread } });
  expect(replies.map((r) => [r.text, r.files?.length])).toEqual([["Look here", 1]]);
});
