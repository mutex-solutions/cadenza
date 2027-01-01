// Settings sync between two browsers of one person: what "Use synced settings" takes, that the newest choice stays when
// the source answers late, and that a choice about notifications goes on even when the tab closes.
import { expect, test, type Browser, type Page } from "@playwright/test";
import { keepFromCrashing } from "../src/firefox.ts";
import { sessionCookie, signInOwner, type Owner } from "../src/owner.ts";
import { startPeopleServer } from "../src/seed-people.ts";
import { startServer, type OwnServer } from "../src/server.ts";

const MERGE = "**/api/v1/settings-sync/notifications";
const slow = { timeout: 15_000 };
let at: OwnServer;
let owner: Owner;
test.beforeEach(async () => {
  at = await startServer();
  owner = await signInOwner(at.url);
});
test.afterEach(() => at.stop());

/** Another browser of the same person, with its own sign-in. */
async function openBrowser(browser: Browser, path: string): Promise<Page> {
  // Let the routes below see every request, also in WebKit.
  const context = await browser.newContext({ baseURL: at.url, serviceWorkers: "block" });
  await keepFromCrashing(context);
  const { token } = await signInOwner(at.url);
  await context.addCookies([{ name: sessionCookie, value: token, url: at.url }]);
  const page = await context.newPage();
  await page.goto(path);
  return page;
}
const syncSwitch = (page: Page) => page.getByRole("switch", { name: "Sync this browser's settings" });
const synced = async (category: string) => (await owner.client.call("synced-settings", { params: { category } })).settings;
const prefs = () => owner.client.call("notification-settings");
/** The next round of sync has come to its last category, so what the ones before it found is on the page. */
const syncedAgain = (page: Page) =>
  page.waitForResponse((r) => r.request().method() === "POST" && r.url().endsWith("/settings-sync/notes"), slow);
const lookAgain = (page: Page) => page.evaluate(() => void window.dispatchEvent(new Event("focus")));

/** Settings → Notifications, once the round of sync that a loaded page begins with is done. */
async function openNotifications(page: Page) {
  const done = syncedAgain(page);
  await page.goto("/settings/notifications");
  await done;
}

/** Turns sync on in a browser that is asked whose settings to use, and takes the synced ones. */
async function useSynced(page: Page) {
  await page.goto("/settings/sync");
  await syncSwitch(page).click();
  await page.getByRole("button", { name: "Use synced settings" }).click();
  await expect(page.getByText(/Synced through .* just now/)).toBeVisible(slow);
}

/** The same person signs out, and in again. */
async function signInAgain(page: Page) {
  await page.goto("/settings/server");
  await page.getByRole("button", { name: "Sign out", exact: true }).first().click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.getByLabel("Password").fill("e2e owner password, not a secret");
  await page.getByRole("button", { name: "Sign in with the password" }).click();
  await expect(page.getByRole("link", { name: "Skip to content" })).toBeAttached(slow);
}

/** The first browser, which syncs its settings as they are from the start. */
async function firstBrowser(browser: Browser) {
  const page = await openBrowser(browser, "/settings/sync");
  await syncSwitch(page).click();
  await expect(page.getByText(/Synced through .* just now/)).toBeVisible(slow);
  return page;
}

test("Use synced settings takes the choices that were never changed, too", async ({ browser }) => {
  test.setTimeout(60_000);
  await firstBrowser(browser);
  const second = await openBrowser(browser, "/settings/notes");
  await second.getByRole("radio", { name: /Agents see the title/ }).click();
  await second.goto("/settings/notifications");
  await second.getByRole("switch", { name: "When an agent asks a question" }).click();
  await expect.poll(async () => (await prefs()).question).toBe(false);
  await useSynced(second);
  expect((await prefs()).question).toBe(true);
  await second.goto("/settings/notes");
  await expect(second.getByRole("radio", { name: /Only you/ })).toBeChecked();
});

test("after answering Which settings and signing in again, the next choice reaches the source", async ({ browser }) => {
  const settings = { appearance: { v: "light", t: 1 } };
  await owner.client.call("synced-settings-merge", { params: { category: "appearance" }, body: { settings } });
  const page = await openBrowser(browser, "/settings/server");
  await useSynced(page);
  const start = async () => (await synced("notes")).notes_start?.v;
  expect(await start()).toBe("owner");

  await signInAgain(page);
  await page.goto("/settings/sync");
  await expect(syncSwitch(page)).toBeChecked();
  await page.goto("/settings/notes");
  await page.getByRole("radio", { name: /Agents see the title/ }).click();
  await expect.poll(start, slow).toBe("level");
});

test("Use synced settings, answered while the source is away, is carried out after signing in again", async ({ browser }) => {
  test.setTimeout(60_000);
  const t = 1;
  const settings = { shows: { v: "nothing", t }, private_titles: { v: true, t } };
  await owner.client.call("synced-settings-merge", { params: { category: "notifications" }, body: { settings } });
  const page = await openBrowser(browser, "/settings/notifications");
  await page.getByRole("radio", { name: /^Everything/ }).click();
  await expect.poll(async () => (await prefs()).shows).toBe("everything");
  await page.goto("/settings/sync");
  await syncSwitch(page).click();
  const answer = page.getByRole("button", { name: "Use synced settings" });
  await expect(answer).toBeVisible();
  const away = "**/api/v1/settings-sync/**";
  await page.route(away, (route) => route.abort());
  await answer.click();
  await expect(page.getByRole("dialog").getByRole("alert")).toBeVisible(slow);
  await signInAgain(page);
  expect((await prefs()).shows).toBe("everything");
  await page.unroute(away);
  await lookAgain(page);
  await expect.poll(async () => (await prefs()).shows, slow).toBe("nothing");
  await page.goto("/settings/sync");
  await expect(page.getByText(/Synced through .* just now/)).toBeVisible(slow);
  expect((await synced("notifications")).shows?.v).toBe("nothing");
});

test("a choice made while the source answers stays, on the page and on the server", async ({ browser }) => {
  test.setTimeout(60_000);
  const page = await firstBrowser(browser);
  await openNotifications(page);
  await expect(page.getByRole("radio", { name: /^Who and where/ })).toBeChecked();
  // Another device chose No names and sent it. This browser's server hasn't heard of that.
  const t = Date.now();
  const body = { settings: { shows: { v: "nothing", t }, private_titles: { v: true, t }, publish: { v: false, t } } };
  await owner.client.call("synced-settings-merge", { params: { category: "notifications" }, body });
  let give = () => {};
  const answer = new Promise<void>((done) => (give = done));
  let asked = () => {};
  const held = new Promise<void>((done) => (asked = done));
  await page.route(
    MERGE,
    async (route) => {
      const response = await route.fetch();
      asked();
      await answer;
      await route.fulfill({ response });
    },
    { times: 1 },
  );
  await lookAgain(page);
  await held;
  await page.getByRole("radio", { name: /^Everything/ }).click();
  await expect.poll(async () => (await prefs()).shows).toBe("everything");
  give();
  // The other choice that came with that answer is taken.
  await expect.poll(async () => (await prefs()).publish, slow).toBe(false);
  await expect(page.getByRole("switch", { name: "When an agent publishes a page" })).not.toBeChecked();
  await expect.poll(async () => (await synced("notifications")).shows?.v, slow).toBe("everything");
  const again = syncedAgain(page);
  await lookAgain(page);
  await again;
  expect((await prefs()).shows).toBe("everything");
  await expect(page.getByRole("radio", { name: /^Everything/ })).toBeChecked();
});

test("No names from another device stays when this browser finds Everything on its server", async ({ browser }) => {
  test.setTimeout(60_000);
  const page = await firstBrowser(browser);
  await openNotifications(page);
  await page.goto("about:blank");
  // While this browser is away: No names on the device that syncs, and Everything on one that doesn't.
  const t = Date.now();
  const settings = { shows: { v: "nothing", t }, private_titles: { v: true, t } };
  await owner.client.call("synced-settings-merge", { params: { category: "notifications" }, body: { settings } });
  const { shows_rev } = await prefs();
  await owner.client.call("notification-settings-change", { body: { shows: "everything", shows_rev } });
  await openNotifications(page);
  await expect(page.getByRole("radio", { name: /^No names/ })).toBeChecked();
  expect((await prefs()).shows).toBe("nothing");
  expect(await synced("notifications")).toMatchObject({ shows: { v: "nothing" }, private_titles: { v: true } });
});

test("sync asked for on the way back to the page stores this browser's settings, also after a reload", async ({ browser }) => {
  const page = await openBrowser(browser, "/");
  // What ticking "Settings sync" while adding a server leaves for the page that opens next.
  await page.evaluate(() => localStorage.setItem("cadenza.settings-sync", JSON.stringify({ on: true, through: "", joined: false })));
  await page.goto("/settings/sync");
  await expect(page.getByText(/Synced through .* just now/)).toBeVisible(slow);
  expect(await synced("appearance")).toHaveProperty("appearance");
  await page.reload();
  await expect(syncSwitch(page)).toBeChecked();
});

for (const [name, leave] of [
  ["stays open", async () => undefined],
  ["is closed right after", (page: Page) => page.close()],
  ["goes to another page right after", (page: Page) => page.goto("about:blank")],
] as const) {
  test(`a choice about notifications reaches the other browser when the tab ${name}`, async ({ browser }) => {
    test.setTimeout(60_000);
    const page = await firstBrowser(browser);
    await openNotifications(page);
    const question = page.getByRole("switch", { name: "When an agent asks a question" });
    await expect(question).toBeChecked();
    const saved = page.waitForResponse((r) => r.url().endsWith("/notifications/settings/change"));
    await question.click();
    await saved;
    await leave(page);
    if (page.isClosed()) {
      // A choice saved just before closing can finish syncing the next time this browser opens the app.
      const reopened = await page.context().newPage();
      await reopened.goto("/");
    }
    await expect.poll(async () => (await synced("notifications")).question?.v, slow).toBe(false);
    const second = await openBrowser(browser, "/settings/sync");
    await useSynced(second);
    await second.goto("/settings/notifications");
    await expect(second.getByRole("switch", { name: "When an agent asks a question" })).not.toBeChecked();
  });
}

test("a delayed Everything never reaches another browser after No names", async ({ browser }) => {
  const page = await firstBrowser(browser);
  await openNotifications(page);
  await expect(page.getByRole("radio", { name: /^Who and where/ })).toBeChecked();
  let accepted!: () => void;
  const held = new Promise<void>((resolve) => (accepted = resolve));
  let release!: () => void;
  const gate = new Promise<void>((resolve) => (release = resolve));
  await page.route(
    "**/notifications/settings/change",
    async (route) => {
      const response = await route.fetch();
      accepted();
      await gate;
      await route.fulfill({ response });
    },
    { times: 1 },
  );
  await page.getByRole("radio", { name: /^Everything/ }).click();
  await held;
  await page.getByRole("radio", { name: /^No names/ }).click();
  await expect.poll(async () => (await synced("notifications")).shows?.v).toBe("nothing");
  await page.route("**/notifications/settings", (route) => route.abort());
  const late = page.waitForResponse((r) => r.url().endsWith("/notifications/settings/change"));
  const sent: unknown[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().endsWith("/settings-sync/notifications"))
      sent.push((r.postDataJSON() as { settings: { shows?: { v: unknown } } }).settings.shows?.v);
  });
  release();
  // An older answer no longer triggers a fresh read. Wait for its body instead.
  await (await late).finished();
  await expect(page.getByRole("radio", { name: /^No names/ })).toBeChecked();
  await page.evaluate(() => void window.dispatchEvent(new Event("pagehide")));
  expect((await prefs()).shows).toBe("nothing");
  expect((await synced("notifications")).shows?.v).toBe("nothing");
  const second = await openBrowser(browser, "/settings/sync");
  await useSynced(second);
  expect(sent).not.toContain("everything");
  expect((await prefs()).shows).toBe("nothing");
});

for (const picks of [
  ["No names", "Everything", "No names"],
  ["Everything", "No names", "Everything"],
])
  test(`${picks.join(", ")} picked before the first answer ends on the last, here and at the source`, async ({ browser }) => {
    const shows = picks[2] === "No names" ? "nothing" : "everything";
    const page = await firstBrowser(browser);
    await openNotifications(page);
    let release!: () => void;
    const gate = new Promise<void>((resolve) => (release = resolve));
    await page.route("**/notifications/settings/change", async (route) => {
      const response = await route.fetch();
      await gate;
      await route.fulfill({ response });
    });
    for (const name of picks) {
      const radio = page.getByRole("radio", { name: new RegExp(`^${name}`) });
      await radio.click();
      await expect(radio).toBeChecked();
    }
    release();
    await expect.poll(async () => (await synced("notifications")).shows?.v, slow).toBe(shows);
    await expect(page.getByRole("group", { name: "Preview" })).toHaveAttribute("aria-busy", "false");
    expect((await prefs()).shows).toBe(shows);
    await expect(page.getByRole("radio", { name: new RegExp(`^${picks[2]}`) })).toBeChecked();
    await expect(page.getByText(/^Not saved/)).toHaveCount(0);
  });

test("somebody else signed in at the source: the page says who and why sync is off, and sends nothing before the answer", async ({
  browser,
}) => {
  test.setTimeout(90_000);
  const source = await startPeopleServer();
  try {
    const ana = await source.join("ana", "Ana");
    const bee = await source.join("bee", "Bee");
    const page = await openBrowser(browser, "/settings/web-sources");
    /** The person at the source's own web app in this browser lets this app sign in as them. */
    const approve = async (token: string, press: () => Promise<void>) => {
      await page.context().addCookies([{ name: sessionCookie, value: token, url: source.server.url }]);
      await press();
      await page.getByRole("button", { name: "Sign in the app" }).click(slow);
      await expect(page).toHaveURL(`${at.url}/`, slow);
    };
    await approve(ana.token, async () => {
      await page.getByRole("button", { name: "Add server" }).click();
      await page.getByRole("textbox", { name: "Address" }).fill(source.server.url);
      await page.getByRole("button", { name: "Continue" }).click();
      await page.getByRole("button", { name: "Add and sign in" }).click();
    });
    await page.goto("/settings/sync");
    await page.getByLabel("Sync through").selectOption(source.server.url);
    await expect(page.getByText(/^Signed in at .+ as Ana$/)).toBeVisible(slow);
    await syncSwitch(page).click();
    await expect(page.getByText(/Synced through .* just now/)).toBeVisible(slow);

    await page.goto("/settings/web-sources");
    await page
      .getByRole("button")
      .filter({ hasText: new URL(source.server.url).host })
      .click();
    await page.getByRole("dialog").getByRole("button", { name: "Sign out", exact: true }).click();
    await approve(bee.token, () => page.getByRole("dialog").getByRole("button", { name: "Sign in again" }).click(slow));
    await page.goto("/settings/sync");
    await expect(page.getByText(/^Signed in at .+ as Bee$/)).toBeVisible(slow);
    await expect(syncSwitch(page)).not.toBeChecked();
    await expect(page.getByText(/^Off since somebody else signed in at /)).toBeVisible();
    await syncSwitch(page).click();
    const ask = page.getByRole("dialog", { name: "Which settings?" });
    await expect(ask).toContainText(", signed in as Bee, has no settings yet.", slow);
    const hers = async () => (await bee.client.call("synced-settings", { params: { category: "appearance" } })).settings;
    expect(await hers()).toEqual({});
    await ask.getByRole("button", { name: "Use this browser's" }).click();
    await expect(page.getByText(/Synced through .* just now/)).toBeVisible(slow);
    expect(await hers()).toHaveProperty("appearance");
    await expect(page.getByText(/^Off since/)).toHaveCount(0);
  } finally {
    await source.stop();
  }
});
