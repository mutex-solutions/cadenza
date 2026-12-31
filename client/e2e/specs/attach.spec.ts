import { expect, test, type Page, type Route } from "@playwright/test";
import type { Session } from "../src/agent.ts";
import { sessionCookie } from "../src/owner.ts";
import { alone, type Alone } from "../src/profile.ts";
import { axeProblems } from "../src/ui/axe.ts";

// Files attached to an answer in a real browser: dropped, pasted and picked, followed while they go up, and got by the agent.
// Let page.route see the requests it holds back.
test.use({ serviceWorkers: "block" });

test.setTimeout(90_000);

let a: Alone;
test.beforeEach(async ({ context }) => {
  a = await alone();
  await context.addCookies([{ name: sessionCookie, value: a.owner.token, url: a.server.url }]);
});
test.afterEach(async () => {
  await a.server.stop();
});

async function artifact(page: Page, { width, dark }: { width: number; dark: boolean }) {
  const q = await a.ask(a.claude, "Queue", "When?");
  await page.setViewportSize({ width, height: width < 600 ? 844 : 900 });
  await page.emulateMedia({ colorScheme: dark ? "dark" : "light" });
  await page.goto(`${a.server.url}/a/${q.thread}`);
  const card = page.getByRole("region", { name: / asks: / });
  await card.getByRole("button", { name: "Attach files", exact: true }).waitFor();
  return { q, card };
}
const text = (name: string, body = name) => ({ name, mimeType: "text/plain", buffer: Buffer.from(body) });

/** Sends a file to the page as the browser does for a paste or a drop. */
const give = (page: Page, how: "paste" | "drop", name: string) =>
  page
    .getByRole("region", { name: / asks: / })
    .getByRole("textbox")
    .evaluate(
      (box, [kind, file]) => {
        const data = new DataTransfer();
        const how = { bubbles: true, cancelable: true };
        const e =
          kind === "paste"
            ? new ClipboardEvent("paste", { ...how, clipboardData: data })
            : new DragEvent("drop", { ...how, dataTransfer: data });
        // Firefox gives a synthetic paste its own clipboard instead of the one passed in.
        const transfer = e instanceof ClipboardEvent ? e.clipboardData : e.dataTransfer;
        transfer!.items.add(new File([file!], file!, { type: "text/plain" }));
        box.dispatchEvent(e);
        return e.defaultPrevented;
      },
      [how, name],
    );

test("dropped, pasted and picked files go with the answer, and the agent gets each once", async ({ page }) => {
  const { q, card } = await artifact(page, { width: 1280, dark: false });
  expect(await give(page, "drop", "dropped.txt")).toBe(true);
  expect(await give(page, "paste", "pasted.txt")).toBe(true);
  await card.locator('input[type="file"]').setInputFiles([text("picked.txt"), text(".env")]);
  await expect(card.getByRole("listitem")).toHaveCount(3);
  await expect(card.getByText(/· ready$/)).toHaveCount(3);
  await expect(card.getByRole("alert")).toContainText(".env");
  // Dropped on the card they are attached, not uploaded as an artifact.
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(await axeProblems(page)).toEqual([]);
  await card.getByRole("textbox").fill("See these");
  const answer = page.waitForResponse(`**/api/v1/questions/${q.question}/answer`);
  await card.getByRole("button", { name: /^Send/ }).click();
  expect((await answer).ok()).toBe(true);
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

for (const scale of [100, 200])
  test(`on a narrow dark screen at ${scale}% Send waits for a file that goes up, and the keyboard takes it off again`, async ({ page }) => {
    const { card } = await artifact(page, { width: 390, dark: true });
    if (scale === 200) await page.addStyleTag({ content: "html { font-size: 200% !important }" });
    let held: Route | undefined;
    await page.route(
      (url) => !url.pathname.startsWith("/api/v1/uploads"),
      (r) => (r.request().method() === "PUT" ? void (held = r) : r.fallback()),
    );
    await card.getByRole("textbox").fill("See this");
    const choosing = page.waitForEvent("filechooser");
    await card.getByRole("button", { name: "Attach files", exact: true }).click();
    await (await choosing).setFiles(text("a-very-long-name-".repeat(8) + ".txt"));
    await expect(card.getByRole("button", { name: "Attach files, 1 attached" })).toHaveText("1");
    const send = card.getByRole("button", { name: /^Send/ });
    if (scale === 100) await expect(card.getByText("1 file still uploading")).toBeVisible();
    await expect(card.getByText(/· \d+%$/)).toBeVisible();
    await expect(send).toBeDisabled();
    await expect(card.getByRole("progressbar")).toBeVisible();
    // The buttons stand where they will stand once the file is up.
    const places = async () => [await send.boundingBox(), await card.getByRole("button", { name: /^Add to queue/ }).boundingBox()];
    const before = await places();
    await expect.poll(() => !!held).toBe(true);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await held!.continue();
    await expect(card.getByText(/· ready$/)).toBeVisible();
    await expect(send).toBeEnabled();
    expect(await places()).toEqual(before);
    for (const b of await card.locator(".cz-attach button").all()) {
      const rect = (await b.boundingBox())!;
      expect(rect.width).toBeGreaterThanOrEqual(44);
      expect(rect.height).toBeGreaterThanOrEqual(44);
    }
    await card.getByRole("button", { name: /^Remove a-very/ }).focus();
    await page.keyboard.press("Enter");
    await expect(card.getByRole("button", { name: "Attach files", exact: true })).toBeFocused();
    await expect(card.getByRole("listitem")).toHaveCount(0);
  });

test("with large text on a narrow screen a file's name has the whole width, and nothing leaves the dialog", async ({ page }) => {
  await artifact(page, { width: 390, dark: false });
  await page.addStyleTag({ content: "html { font-size: 200% !important }" });
  await page.route(
    (url) => url.pathname.startsWith("/api/v1/uploads"),
    (r) => r.abort(),
  );
  await page.keyboard.press("c");
  const dialog = page.getByRole("dialog", { name: "Comment" });
  await dialog.locator('input[type="file"]').setInputFiles(text("hoa-don-thang-12.txt"));
  await expect(dialog.getByText(/· waiting$/)).toBeVisible();
  const list = (await dialog.getByRole("list", { name: "Attached files" }).boundingBox())!;
  const name = (await dialog.locator("li b").boundingBox())!;
  expect(name.width).toBeGreaterThan(list.width * 0.8);
  await expect(dialog.getByRole("button", { name: "Send", exact: true })).toBeVisible();
  // Reconnecting removes Try again. Measure all the buttons in one frame, not by a list of positions that can change.
  const { edge, rights } = await dialog.evaluate((d) => {
    const buttons = d.querySelectorAll('button, [role~="button" i], input:is([type=button], [type=submit], [type=reset], [type=image])');
    return { edge: d.getBoundingClientRect().right, rights: Array.from(buttons, (b) => b.getBoundingClientRect().right) };
  });
  expect(rights.length).toBeGreaterThan(0);
  for (const right of rights) expect(right).toBeLessThanOrEqual(edge);
  expect(await dialog.evaluate((d) => [d, ...d.querySelectorAll("form")].every((e) => e.scrollWidth <= e.clientWidth))).toBe(true);
});

test("the files of a sent answer stand apart, each with its own room", async ({ page }) => {
  const { card } = await artifact(page, { width: 1280, dark: false });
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

test("a comment with a file whose answer got lost is there once, also when it is sent again", async ({ page }) => {
  const { q } = await artifact(page, { width: 1280, dark: false });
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
  const add = dialog.getByRole("button", { name: "Send" });
  await add.click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  // The artifact shows that it arrived.
  await expect(page.locator(".reply").getByText("Look here")).toHaveCount(1);
  if (await add.isEnabled()) await add.click();
  await expect(dialog).toBeHidden();
  const { replies } = await a.owner.client.call("thread-view", { params: { id: q.thread } });
  expect(replies.map((r) => [r.text, r.files?.length])).toEqual([["Look here", 1]]);
});
