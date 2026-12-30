// A server set up anew at the same address, with a new database. Its first account has the same id as the old one's, and
// it is still another server: what was written for the old one never reaches it, and waits until that one is back.
import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import { canvasText, canvasTexts, notSaved } from "../src/canvas.ts";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { startPeopleServer } from "../src/seed-people.ts";
import { startServer, type OwnServer } from "../src/server.ts";

// Let the browser routes below see every save, also in WebKit.
test.use({ serviceWorkers: "block" });

const WORDS = "Pay rise for Binh, only for the old server";
const SAID = "Another server is at this address now. Unsent notes for the old one stay in this browser.";
const slow = { timeout: 20_000 };
const inside = (page: Page) => page.getByRole("link", { name: "Skip to content" });
const kept = (page: Page) => page.evaluate(() => Object.entries(localStorage).filter(([k]) => k.startsWith("cadenza.unsent/")));
const server = (page: Page) => page.evaluate(() => localStorage.getItem("cadenza.server/home"));

/** Signs in with the password, as a person does. */
async function signIn(page: Page): Promise<void> {
  const password = page.getByLabel("Password");
  const unfold = page.getByRole("button", { name: /password/i });
  await expect(password.or(unfold).first()).toBeVisible(slow);
  if (!(await password.isVisible())) await unfold.first().click();
  await password.fill("e2e owner password, not a secret");
  await page.getByRole("button", { name: "Sign in with the password" }).click();
  await expect(inside(page)).toBeAttached(slow);
}

/** A tab at a path, signed in with this session from now on. */
async function open(context: BrowserContext, at: OwnServer, path: string, token?: string): Promise<Page> {
  if (token) await context.addCookies([{ name: sessionCookie, value: token, url: at.url }]);
  const page = await context.newPage();
  await page.goto(at.url + path);
  return page;
}

/** Types a note the server never gets, and closes the tab. */
async function writeUnsent(context: BrowserContext, at: OwnServer, token: string): Promise<void> {
  const page = await open(context, at, "/new", token);
  await page.route("**/api/v1/drafts", (r) => (r.request().method() === "POST" ? r.abort() : r.continue()));
  await canvasText(page).click();
  await page.keyboard.insertText(`Plan\n${WORDS}`);
  await expect(notSaved(page)).toBeVisible(slow);
  await at.outage(() => page.close());
}

test("a new server at the old address gets nothing written for the one before, which has it when it is back", async ({ context }) => {
  test.setTimeout(120_000);
  const at = await startServer();
  try {
    await writeUnsent(context, at, (await signInOwner(at.url)).token);
    const restore = await at.keep();

    await at.anew();
    const anew = await signInOwner(at.url);
    const page = await open(context, at, "/");
    const before = await kept(page);
    const first = await server(page);
    expect(JSON.stringify(before)).toContain(WORDS);
    await signIn(page);
    await expect(page.getByText(SAID)).toBeVisible(slow);
    expect(await server(page)).not.toBe(first);
    await page.reload();
    await expect(inside(page)).toBeAttached(slow);
    await page.waitForLoadState("networkidle");
    expect(await canvasTexts(anew.client)).toEqual([]);
    // Where it was: neither moved nor copied.
    expect(await kept(page)).toEqual(before);

    // The old one's data again: it has the same id, and what was written for it goes there.
    await restore();
    const back = await signInOwner(at.url);
    await page.reload();
    await signIn(page);
    await expect.poll(async () => (await canvasTexts(back.client)).join(), slow).toContain(WORDS);
    expect(await server(page)).toBe(first);
    await expect.poll(async () => JSON.stringify(await kept(page)), slow).not.toContain(WORDS);
  } finally {
    await at.stop();
  }
});

test("the new server need not give a file for that, and another tab starts over there", async ({ context }) => {
  test.setTimeout(120_000);
  const at = await startServer();
  try {
    await writeUnsent(context, at, (await signInOwner(at.url)).token);
    // The text is not sent before the other server takes the place of this one.
    await context.route("**/api/v1/drafts", (r) => (r.request().method() === "POST" ? r.abort() : r.continue()));
    const [page, other] = [await open(context, at, "/"), await open(context, at, "/")];
    for (const p of [page, other]) await expect(inside(p)).toBeAttached(slow);
    const loaded = () => page.evaluate(() => performance.getEntriesByType("resource").some((e) => /\/forgetAccount-/.test(e.name)));
    await expect.poll(loaded, slow).toBe(true);
    const before = await kept(page);

    // Both tabs first hear from the replacement when setup is complete.
    await context.setOffline(true);
    await at.anew();
    await signInOwner(at.url);
    await context.setOffline(false);
    for (const p of [page, other]) await p.evaluate(() => window.dispatchEvent(new Event("online")));
    await expect(page.getByRole("button", { name: /password/i }).first()).toBeVisible(slow);
    await page.route("**/assets/**", (r) => r.abort());
    await signIn(page);
    await expect(page.getByText(SAID)).toBeVisible(slow);
    expect(await kept(page)).toEqual(before);
    // It shares the sign-in, and nobody has to do anything there.
    await expect(inside(other)).toBeAttached(slow);
    await other.goto(`${at.url}/new`);
    await expect(canvasText(other)).toBeVisible(slow);
    await expect(canvasText(other)).not.toContainText(WORDS);
  } finally {
    await at.stop();
  }
});

test("an emailed link that signs somebody else in leaves nothing of what the one before searched for", async ({ context }) => {
  test.setTimeout(90_000);
  const people = await startPeopleServer();
  try {
    const ann = await people.join("ann", "Ann");
    await context.addCookies([{ name: sessionCookie, value: ann.token, url: people.server.url }]);
    const page = await context.newPage();
    await page.goto(people.server.url);
    await page.getByRole("searchbox", { name: "Find an artifact" }).fill("salary");
    await expect(page).toHaveURL(/q=salary/);
    const then = await page.evaluate(() => history.length);
    const from = people.sink.mail.length;
    await page.evaluate(async () => {
      const body = JSON.stringify({ email: "binh@acme.dev" });
      await fetch("/api/v1/auth/email", { method: "POST", headers: { "content-type": "application/json" }, body });
    });
    await page.goto(await people.sink.linkFor("binh@acme.dev", "#token=", from));
    await page.getByRole("button", { name: "Not now", exact: true }).click(slow);
    await expect(inside(page)).toBeAttached(slow);
    // To the entry with the search, past what signing in added.
    const loaded = page.waitForEvent("load");
    await page.evaluate((n) => history.go(n - history.length), then);
    await loaded;
    await expect(inside(page)).toBeAttached(slow);
    await page.waitForLoadState("networkidle");
    await expect(page.getByRole("searchbox", { name: "Find an artifact" })).toHaveValue("");
  } finally {
    await people.stop();
  }
});
