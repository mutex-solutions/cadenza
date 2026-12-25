import { expect, test, type Page } from "@playwright/test";
import { Machine, type Session } from "../src/agent.ts";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { startServer, type OwnServer } from "../src/server.ts";

// Search inside the content, as the owner sees it: what the agents posted through the real CLI, on a server of its own.

const claude: Session = { agent: "claude-code", id: "search-1", repo: "shop-web" };
const codex: Session = { agent: "codex", id: "search-2", repo: "payments-api" };

let server: OwnServer;
let token: string;
let machine: Machine;

test.beforeAll(async () => {
  server = await startServer();
  const owner = await signInOwner(server.url);
  token = owner.token;
  machine = await Machine.pair(server.url, owner, "vm0", server.dir);
});
test.afterAll(async () => server?.stop());

const post = (s: Session, title: string, body: string, ...more: string[]) =>
  machine.json<{ thread: string }>(s, [
    "post",
    ...(more.length ? more : ["--new"]),
    "--title",
    title,
    "--template",
    "note",
    "--data",
    JSON.stringify({ body }),
  ]);
const row = (page: Page, title: string) => page.locator("[data-row]").filter({ hasText: title });
async function search(page: Page, words: string): Promise<void> {
  await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
  await page.goto(server.url);
  await page.getByRole("searchbox", { name: "Find an artifact" }).fill(words);
}

test("search finds words inside the newest version, says where, and forgets the version before", async ({ page }) => {
  const { thread } = await post(claude, "Trip notes", "We sleep in Đà Nẵng and see the walrus");
  await search(page, "da nang walrus");
  await expect(row(page, "Trip notes")).toContainText("Found in the text");
  await post(claude, "Trip notes", "We sleep in Huế", "--artifact", thread);
  await expect(page.getByText("Nothing matches “da nang walrus”.")).toBeVisible();
});

test("without the server, a row doesn't say a new search was found in it", async ({ page }) => {
  await post(codex, "Bird list", "One tapir too many");
  await search(page, "tapir");
  await expect(row(page, "Bird list")).toContainText("Found in the text");
  await page.context().setOffline(true);
  await page.getByRole("searchbox", { name: "Find an artifact" }).fill("lemur");
  await expect(page.getByText("Can't reach the server.")).toBeVisible();
  await expect(row(page, "Bird list")).toBeVisible();
  await expect(page.getByText("Found in the text")).toBeHidden();
  await expect(page.getByText("match “lemur”")).toBeHidden();
});

test("a row found in the text opens the version with that text, also after a newer question", async ({ page }) => {
  const { thread } = await post(claude, "Move the tables", `${"First we copy everything. ".repeat(20)}\n\nThen comes the axolotl.`);
  await machine.json(claude, [
    "ask",
    "Shall we start?",
    "--artifact",
    thread,
    "--why",
    "Few users",
    "--if-yes",
    "I start",
    "--if-no",
    "I wait",
  ]);
  await post(codex, "Feed the animals", "The axolotl eats at noon.");
  await search(page, "axolotl");
  await expect(row(page, "Feed the animals")).toBeVisible();
  await expect(row(page, "Move the tables")).toContainText("Found in the text");
  await row(page, "Move the tables").click();
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  await expect(page.getByText("Then comes the axolotl.")).toBeVisible();
  // Back on the library, focus is on this row again, not on the first one.
  await page.keyboard.press("u");
  await expect(row(page, "Move the tables")).toBeFocused();
});
