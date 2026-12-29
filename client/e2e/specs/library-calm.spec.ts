import { execFileSync } from "node:child_process";
import { join } from "node:path";
import { test as base, expect, type Page } from "@playwright/test";
import { Machine, type Session } from "../src/agent.ts";
import { sessionCookie, signInOwner, type Owner } from "../src/owner.ts";
import { exampleData } from "../src/seed.ts";
import { startServer } from "../src/server.ts";

// Five rows per session, old sessions on one line, and rows that stay: what a person sees with two agents at work.
// Each test has a server of its own, because it decides how many artifacts there are and how old.

const claude: Session = { agent: "claude-code", id: "calm-claude", repo: "shop-web" };
const old: Session = { agent: "claude-code", id: "calm-old", repo: "old-repo" };
const codex: Session = { agent: "codex", id: "calm-codex", repo: "payments-api" };

interface Calm {
  owner: Owner;
  url: string;
  /** Posts artifacts as an agent, a few at a time; answers with their ids. */
  post(s: Session, titles: string[], review?: boolean): Promise<string[]>;
  ask(s: Session, id: string): Promise<unknown>;
  /** Posts the artifact's next version. */
  version(s: Session, id: string, title: string): Promise<unknown>;
  /** Makes artifacts four days old. */
  age(ids: string[]): void;
}

const test = base.extend<{ calm: Calm }>({
  calm: async ({ context }, use) => {
    const server = await startServer();
    try {
      const owner = await signInOwner(server.url);
      const [vm0, macbook] = await Promise.all(["vm0", "macbook"].map((n) => Machine.pair(server.url, owner, n, server.dir)));
      await context.addCookies([{ name: sessionCookie, value: owner.token, url: server.url }]);
      const on = (s: Session) => (s === codex ? macbook! : vm0!);
      const data = JSON.stringify(await exampleData("data-report"));
      const one = async (s: Session, title: string, review: boolean) => {
        const args = ["post", "--new", "--title", title, "--template", "data-report", "--data", data, ...(review ? ["--review"] : [])];
        return (await on(s).json<{ thread: string }>(s, args)).thread;
      };
      await use({
        owner,
        url: server.url,
        post: async (s, titles, review = false) => {
          const ids = [await one(s, titles[0]!, review)];
          for (let i = 1; i < titles.length; i += 8) ids.push(...(await Promise.all(titles.slice(i, i + 8).map((t) => one(s, t, review)))));
          return ids;
        },
        ask: (s, id) => on(s).json(s, ["ask", "Go on?", "--artifact", id, "--why", "w", "--if-yes", "y", "--if-no", "n"]),
        version: (s, id, title) => on(s).json(s, ["post", "--artifact", id, "--title", title, "--template", "data-report", "--data", data]),
        age: (ids) => {
          const sql = "UPDATE threads SET updated_at = updated_at - 4 * 86400000 WHERE id = ?";
          const run = `import sqlite3,sys;c=sqlite3.connect(sys.argv[1],timeout=10);c.executemany(${JSON.stringify(sql)},[(i,) for i in sys.argv[2:]]);c.commit()`;
          execFileSync("python3", ["-c", run, join(server.dir, "data", "cadenza.db"), ...ids]);
        },
      });
    } finally {
      await server.stop();
    }
  },
});

/** With the headings of each computer, as somebody who chose them. */
const byClient = (page: Page) => page.addInitScript(() => localStorage.setItem("cadenza.groupBy", "client"));
const many = (n: number, title: string) => Array.from({ length: n }, (_, i) => `${title} ${i + 1}`);
const row = (page: Page, id: string) => page.locator(`[data-row="${id}"]`);
const needsYou = (page: Page) => page.getByRole("button", { name: /^Needs you/ });

test("a long session doesn't keep another computer's work off the list", async ({ calm, page }) => {
  await byClient(page);
  await calm.post(codex, ["Codex note"]);
  await calm.post(claude, many(110, "Claude report"));
  await page.goto(calm.url);
  await expect(page.getByRole("link", { name: /Claude report/ }).first()).toBeVisible();
  await page.mouse.wheel(0, 3000);
  await expect(page.getByRole("link", { name: /Codex note/ })).toBeVisible();
});

test("a double click on Show more stays in the library", async ({ calm, page }) => {
  await calm.post(claude, many(12, "Claude report"));
  await page.goto(calm.url);
  await page.getByRole("button", { name: /^Show 5 more/ }).dblclick();
  await expect(page.locator("[data-row]")).toHaveCount(10);
  await expect(page).toHaveURL(`${calm.url}/`);
});

test("a row that needs you shows below the five newest", async ({ calm, page }) => {
  const [asks] = await calm.post(claude, many(1, "Oldest report"));
  await calm.post(claude, many(6, "Claude report"));
  await calm.ask(claude, asks!);
  // Asking is news: the six come after it again.
  calm.age([asks!]);
  await page.goto(calm.url);
  await expect(row(page, asks!)).toBeVisible();
  await expect(page.locator("[data-row]")).toHaveCount(6);
  await page.getByRole("button", { name: /^Show 1 more/ }).click();
  await expect(page.locator("[data-row]")).toHaveCount(7);
});

test("the icon of Needs you has the colour of its words, pressed too", async ({ calm, page }) => {
  await calm.post(claude, ["Need one"], true);
  await page.goto(calm.url);
  await needsYou(page).click();
  await expect(needsYou(page)).toHaveAttribute("aria-pressed", "true");
  const colours = () => needsYou(page).evaluate((el) => [getComputedStyle(el.querySelector("svg")!).color, getComputedStyle(el).color]);
  await expect.poll(async () => new Set(await colours()).size).toBe(1);
});

test("an old session that starts to need you comes into sight without a reload", async ({ calm, page }) => {
  await byClient(page);
  const [id] = await calm.post(old, ["Old report"]);
  calm.age([id!]);
  await calm.post(claude, ["Claude report"]);
  await page.goto(calm.url);
  await expect(page.getByRole("button", { name: /^Older sessions/ })).toBeVisible();
  await expect(row(page, id!)).toBeHidden();
  await calm.ask(old, id!);
  await expect(page.getByText("1 needs you").first()).toBeVisible();
  await expect(row(page, id!)).toBeVisible();
});

test("under Needs you, what was archived elsewhere leaves at once and isn't Done", async ({ calm, page }) => {
  const [one, two] = await calm.post(claude, ["Need one", "Need two"], true);
  await page.goto(calm.url);
  await needsYou(page).click();
  await expect(row(page, one!)).toBeVisible();
  await calm.owner.client.call("thread-status", { params: { id: one! }, body: { status: "archived" } });
  await expect(page.getByText(/^1 of/)).toBeVisible();
  await expect(row(page, two!)).toBeVisible();
  await expect(row(page, one!)).toBeHidden();
});

test("doesn't say that nothing needs you while a new request waits behind the button", async ({ calm, page }) => {
  const [id] = await calm.post(claude, ["Need one"], true);
  await page.goto(calm.url);
  await needsYou(page).click();
  await row(page, id!).click();
  await page
    .getByRole("button", { name: /^Approve/ })
    .first()
    .click();
  await expect(page.getByText("Approved").first()).toBeVisible();
  await page.goBack();
  await expect(page.getByText("Nothing needs you.")).toBeVisible();
  await calm.post(codex, ["Need two"], true);
  await expect(page.getByRole("button", { name: /1 new (or changed )?artifact\. Show/ })).toBeVisible();
  await expect(page.getByText("Nothing needs you.")).toBeHidden();
});

test("the sidebar shows the open artifact in a group you folded", async ({ calm, page }) => {
  await byClient(page);
  const [id] = await calm.post(claude, ["Claude report 1", "Claude report 2"]);
  await page.goto(`${calm.url}/t/${id!}`);
  await expect(row(page, id!)).toBeVisible();
  await page.getByRole("complementary", { name: "Sidebar" }).getByRole("button", { name: /^vm0/ }).click();
  await expect(page.getByRole("link", { name: /Claude report 2/ })).toBeHidden();
  await expect(row(page, id!)).toBeVisible();
});

test("the sidebar shows the open artifact when its row lies further down than what is loaded", async ({ calm, page }) => {
  const [id] = await calm.post(old, ["Old report"]);
  calm.age([id!]);
  await calm.post(claude, many(110, "Claude report"));
  await page.goto(`${calm.url}/t/${id!}`);
  await expect(page.getByRole("heading", { level: 1, name: "Old report" })).toBeVisible();
  await expect(row(page, id!)).toBeVisible();
});

test("what you read in one browser is read in your other one, where it stands", async ({ calm, page, browser }) => {
  const [older] = await calm.post(claude, ["Older report"]);
  const [newer] = await calm.post(claude, ["Newer report"]);
  const context = await browser.newContext({ baseURL: calm.url, viewport: { width: 1280, height: 800 } });
  try {
    await context.addCookies([{ name: sessionCookie, value: calm.owner.token, url: calm.url }]);
    const other = await context.newPage();
    const unread = (id: string) => other.locator(`[data-row="${id}"]:is([aria-label$=", new"], [aria-label$=", updated"])`);
    const places = () =>
      other
        .locator("[data-row]")
        .evaluateAll((rows) => rows.map((r) => `${r.getAttribute("data-row")} ${Math.round(r.getBoundingClientRect().top)}`));
    await other.addInitScript(() => localStorage.setItem("cadenza.groupBy", "date"));
    await other.goto(calm.url);
    await expect(unread(older!)).toBeVisible();
    await expect(unread(newer!)).toBeVisible();
    const pill = other.getByRole("button", { name: /1 update/ });
    await calm.version(claude, older!, "Second version");
    await expect(pill).toBeVisible();
    await expect(unread(older!)).toBeVisible();
    const before = await places();
    const asked: string[] = [];
    other.on("request", (r) => r.url().includes("/api/") && asked.push(r.url()));
    await page.goto(`${calm.url}/a/${older}`);
    await expect(unread(older!)).toHaveCount(0);
    await expect(pill).toHaveCount(0);
    await expect(unread(newer!)).toBeVisible();
    expect(await places()).toEqual(before);
    expect(asked).toEqual([]);
    // Nobody looks at it any more: its next version is new in both.
    await page.goto(calm.url);
    await calm.version(claude, older!, "Third version");
    await expect(unread(older!)).toBeVisible();
    await expect(pill).toBeVisible();
  } finally {
    await context.close();
  }
});
