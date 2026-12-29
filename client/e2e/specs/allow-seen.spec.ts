import type { Page } from "@playwright/test";
import { test, expect, type Cadenza } from "../src/fixtures.ts";
import { sessions } from "../src/scenario.ts";
import { exampleData } from "../src/seed.ts";
import { whileAgentsAsk } from "../src/seed-share.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

// Allow on an agent's publish request sends only a version the owner had time to see, by the number the page uses.

/** Claude Code posts, Gemini on the same computer asks to publish, both through the real CLI. */
function agents({ seed, owner }: Cadenza) {
  const m = seed.machines.vm0;
  return {
    async post(title: string, summary: string, artifact?: string): Promise<string> {
      const data = JSON.stringify(await exampleData("data-report"));
      const where = artifact ? ["--artifact", artifact] : ["--new"];
      const args = ["post", ...where, "--title", title, "--summary", summary, "--template", "data-report", "--data", data];
      return (await m.json<{ thread: string }>(sessions.s1, args)).thread;
    },
    async pages(title: string, n: number, artifact?: string): Promise<string> {
      const page = (i: number) => ({ id: `p${i}`, title: `Page ${i}`, blocks: [{ block: "text", value: `Text ${i}` }] });
      const data = JSON.stringify({ $pages: Array.from({ length: n }, (_, i) => page(i + 1)) });
      const where = artifact ? ["--artifact", artifact] : ["--new"];
      return (await m.json<{ thread: string }>(sessions.s1, ["post", ...where, "--title", title, "--data", data])).thread;
    },
    async asks(artifact: string, ...more: string[]): Promise<void> {
      const r = await whileAgentsAsk(owner, seed.host!, () => m.run(sessions.s2, ["share", artifact, "--to", "Mutex share", ...more]));
      expect(r.code, r.stderr).toBe(2);
    },
    question: (artifact: string) =>
      m.json(sessions.s1, ["ask", "Blue?", "--why", "Unclear", "--if-yes", "I use it", "--if-no", "I don't", "--artifact", artifact]),
    async out(artifact: string): Promise<string[]> {
      const { copies } = await owner.client.call("artifact-copies", { params: { id: artifact } });
      return copies.map((c) => `version ${c.version} ${c.sync}`);
    },
  };
}

const cards = (page: Page) => page.getByRole("region", { name: /wants to publish/ });
const allow = (page: Page) => page.getByRole("button", { name: /Allow publishing/ });

/** Keeps the card as it is until it is answered, as on a slow connection: until then the list says what it says now. */
async function staysStale(page: Page): Promise<void> {
  const list = /\/api\/v1\/publish-requests$/;
  const body = await page.evaluate(() => fetch("/api/v1/publish-requests").then((r) => r.text()));
  let answered = false;
  await page.route(/\/publish-requests\/.*\/decide$/, async (r) => {
    answered = true;
    await r.continue();
  });
  await page.route(list, (r) => (answered ? r.continue() : r.fulfill({ contentType: "application/json", body })));
}

/** Taps Allow, and again the moment something else can be allowed in that place: the second tap of a double tap. */
async function tapTwice(page: Page): Promise<void> {
  await expect(allow(page).first()).toBeEnabled();
  const second = page.evaluate(
    () =>
      new Promise<void>((done) => {
        const cards = document.querySelector("#requests")!;
        const button = () => [...cards.querySelectorAll("button")].find((b) => b.textContent?.startsWith("Allow publishing"));
        // The request and its version, without the refusal: it may show before the new version does.
        const shown = () =>
          `${cards.querySelectorAll(".cz-ask").length} ${/Version \d+ · (Once|Keeps)/.exec(cards.textContent ?? "")?.[0]}`;
        const before = shown();
        const deny = () => [...cards.querySelectorAll("button")].find((b) => b.textContent?.startsWith("Don't allow"));
        new MutationObserver((_, watch) => {
          // Not while the first answer is still under way: every button is off then.
          if (shown() === before || deny()?.disabled !== false) return;
          watch.disconnect();
          button()?.click();
          done();
        }).observe(cards, { subtree: true, childList: true, characterData: true, attributes: true });
      }),
  );
  const answers: string[] = [];
  page.on("request", (r) => {
    if (r.url().endsWith("/decide")) answers.push(r.postData() ?? "");
  });
  await allow(page).first().click();
  await second;
  // A wrong second answer goes out at once; give it the time to.
  await page.waitForTimeout(500);
  expect(answers).toHaveLength(1);
}

test("a double tap on a stale card sends nothing", async ({ page, cadenza }) => {
  const a = agents(cadenza);
  const id = await a.post("Stale double tap", "first");
  await a.asks(id);
  await page.goto(`/t/${id}`);
  await expect(cards(page)).toContainText("Version 1 · Once");
  await staysStale(page);
  await a.post("Stale double tap", "second", id);
  await tapTwice(page);
  expect(await a.out(id)).toEqual([]);
  await expect(cards(page)).toContainText("Version 2 · Once");
});

test("a double tap answers one of two requests", async ({ page, cadenza }) => {
  const a = agents(cadenza);
  const id = await a.post("Two requests", "first");
  await a.asks(id);
  await a.asks(id, "--sync");
  await page.goto(`/t/${id}`);
  await expect(cards(page)).toHaveCount(2);
  await tapTwice(page);
  expect(await a.out(id)).toEqual(["version 1 manual"]);
});

test("the card names the version as the tabs do", async ({ page, cadenza }) => {
  const a = agents(cadenza);
  const id = await a.post("Question between", "first");
  await a.question(id);
  await a.post("Question between", "second", id);
  await a.asks(id);
  await page.goto(`/t/${id}`);
  await expect(page.getByRole("tab", { selected: true })).toContainText("Version 2");
  await expect(cards(page)).toContainText("Version 2 · Once");
});

test("the card follows a version that arrives while it is open", async ({ page, cadenza }) => {
  const a = agents(cadenza);
  const id = await a.post("Arrives", "first");
  await a.asks(id);
  await page.goto(`/t/${id}`);
  await expect(cards(page)).toContainText("Version 1 · Once");
  await a.post("Arrives", "second", id);
  await expect(page.getByRole("tab", { selected: true })).toContainText("Version 2");
  await expect(cards(page)).toContainText("Version 2 · Once");
});

test("a stale Allow sends nothing, and the next one sends the version shown", async ({ page, cadenza }) => {
  const a = agents(cadenza);
  const id = await a.post("Stale single tap", "first");
  await a.asks(id);
  await page.goto(`/t/${id}`);
  await expect(cards(page)).toContainText("Version 1 · Once");
  await staysStale(page);
  await a.post("Stale single tap", "second", id);
  await allow(page).click();
  await expect(cards(page)).toContainText("Version 2 · Once");
  await expect(page.getByRole("alert")).toContainText("it is now version 2");
  expect(await a.out(id)).toEqual([]);
  await allow(page).click();
  await expect(cards(page)).toHaveCount(0);
  expect(await a.out(id)).toEqual(["version 2 manual"]);
});

test("the card says how many pages go out, and follows a newer version", async ({ page, cadenza }) => {
  const a = agents(cadenza);
  const id = await a.pages("Pages go out", 3);
  await a.asks(id);
  await page.goto(`/t/${id}`);
  await expect(cards(page)).toContainText("All 3 pages are shared, including collapsed parts.");
  await a.pages("Pages go out", 5, id);
  await expect(cards(page)).toContainText("Version 2 · Once");
  await expect(cards(page)).toContainText("All 5 pages are shared, including collapsed parts.");
  await a.pages("Pages go out", 1, id);
  await expect(cards(page)).toContainText("Version 3 · Once");
  await expect(cards(page)).not.toContainText("pages are shared");
});
