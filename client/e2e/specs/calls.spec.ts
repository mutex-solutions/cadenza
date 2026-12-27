// A signed-in browser against the worker's real server. Compare multisets: parallel reads can arrive in either order.
import type { Page, Request } from "@playwright/test";
import type { App } from "../src/app.ts";
import { expect, test } from "../src/fixtures.ts";
import { artifacts } from "../src/scenario.ts";

function record(page: Page, app: App) {
  const calls: string[] = [];
  const pending = new Set<Request>();
  let activity = 0,
    previous = -1;
  const idle = () => {
    const stable = activity === previous;
    previous = activity;
    return stable && pending.size === 0;
  };
  const finished = (r: Request) => {
    if (pending.delete(r)) activity++;
  };
  page.on("requestfinished", finished);
  page.on("requestfailed", finished);
  page.on("response", (r) => {
    if (r.request().resourceType() === "eventsource") finished(r.request());
  });
  page.on("request", (r) => {
    pending.add(r);
    activity++;
    const url = new URL(r.url());
    if (!url.pathname.startsWith("/api/")) return;
    const path = url.pathname
      .replace(/^\/api\/v1\//, "")
      .replace(app.id("a3"), "A")
      .replace(app.id("a5"), "B")
      .replace(/^share-hosts\/[^/]+\//, "share-hosts/H/");
    calls.push(`${r.method()} ${path}${url.search}`);
  });
  // Include trailing debounced reads. Never drain while an earlier response can still start another read.
  const settle = async () => {
    previous = -1;
    await expect.poll(idle, { intervals: [600] }).toBeTruthy();
    return calls.splice(0).sort();
  };
  const check = async (...expected: string[]) => expect(await settle()).toEqual(expected.sort());
  return { idle, check, settle };
}
const list = "GET library?sessions=true&limit=50&originals=true";
const result = "GET library?q=queue&limit=50&originals=true";
const row = (app: App) => app.row(/Pick a job queue/).first();
async function searched(app: App) {
  const recorded = record(app.page, app);
  await app.gotoLibrary();
  await row(app).waitFor();
  await recorded.settle();
  await app.search.fill("queue");
  await expect(app.resultLine).toContainText("queue");
  await recorded.settle();
  return recorded;
}

test("calls: signed-in library, scroll and search", async ({ app, page }) => {
  // Let the lazy request panel subscribe before the stream's startup resync.
  let release!: () => void;
  const ready = new Promise<void>((done) => {
    release = done;
  });
  await page.route("**/api/v1/events/stream", async (route) => {
    await ready;
    await route.continue();
  });
  const { check } = record(page, app);
  const usage = page.waitForResponse("**/api/v1/account/usage");
  const subscribed = page.waitForResponse("**/api/v1/shared?pages=true&what=copy%2Cpage%2Coriginal");
  await app.gotoLibrary();
  await row(app).waitFor();
  await (await subscribed).finished();
  await (await usage).finished();
  const caughtUp = page.waitForResponse("**/api/v1/library?**");
  const opened = page.waitForResponse((r) => r.url().includes("/events/stream"));
  release();
  await opened;
  await (await caughtUp).finished();
  await check(
    "GET version",
    "GET me",
    "GET people",
    "GET machines",
    "GET drafts",
    list,
    "GET trusted-devices/requests",
    "GET shared?pages=true&what=copy%2Cpage%2Coriginal",
    "GET events/stream",
    "GET agent-publishing",
    "GET account/usage",
    "GET account/usage",
    "GET shared?pages=true&what=copy%2Cpage%2Coriginal",
    "GET drafts",
    list,
    "GET me",
  );
  await page.mouse.wheel(0, 1500);
  await app.search.fill("queue");
  await expect(app.resultLine).toContainText("queue");
  await check(result);
});
test("calls: open, back and reopen a search result", async ({ app, page }) => {
  const { check, idle } = await searched(app);
  const detail = [
    "GET threads/A",
    "GET artifacts/A/sharing",
    "GET artifacts/A/mentions",
    "GET artifacts/A/trace?limit=1",
    "GET artifacts/A/access",
    "GET access",
    "GET access-requests",
    "GET machines",
    "GET sessions",
    "GET publish-requests",
    "POST threads/A/read",
  ];
  // The roster can arrive before the artifact. Trace must use the cached sharing capability, not ask again.
  let idleWhileWaiting: boolean | undefined;
  const sharing = page.waitForResponse(`**/api/v1/artifacts/${app.id("a3")}/sharing`);
  await page.route(
    `**/api/v1/threads/${app.id("a3")}`,
    async (route) => {
      await (await sharing).finished();
      // Two samples with the same count must not end the step while the thread is still held.
      idle();
      idleWhileWaiting = idle();
      await route.continue();
    },
    { times: 1 },
  );
  await row(app).click();
  await app.card(/asks/).first().waitFor();
  expect(idleWhileWaiting).toBe(false);
  await check(...detail);
  await page.goBack();
  await row(app).waitFor();
  await check("GET account/usage");
  await row(app).click();
  await app.card(/asks/).first().waitFor();
  await check(...detail);
});
test("calls: unrelated agent post while reading", async ({ app, page }) => {
  const { check, settle } = await searched(app);
  await row(app).click();
  await app.card(/asks/).first().waitFor();
  await settle();
  const refreshed = page.waitForResponse("**/api/v1/library?q=queue&limit=50&originals=true");
  await app.arrive("another", { ...artifacts.a3, title: "Another queue" });
  await (await refreshed).finished();
  await check(result);
});
test("calls: open and close Share", async ({ app, page }) => {
  const { check, settle } = record(page, app);
  await app.open("a5");
  await settle();
  await app.moreMenu("Share");
  await app.share.getByRole("radio", { name: "Publish" }).waitFor();
  await page.keyboard.press("Escape");
  await app.share.waitFor({ state: "hidden" });
  await check(
    "GET share-hosts",
    "GET artifacts/B/copies",
    "GET artifacts/B/sharing",
    "GET version",
    "GET share-hosts/H/handle",
    "GET share-hosts/H/can",
  );
});
test("calls: Settings", async ({ app, page }) => {
  const { check, settle } = record(page, app);
  await app.gotoLibrary();
  await row(app).waitFor();
  await settle();
  await page.keyboard.press("g");
  await page.keyboard.press("s");
  await page.waitForURL("**/settings");
  await check(
    "GET access",
    "GET machines",
    "GET sessions",
    "GET grants",
    "GET mutes",
    "GET access-requests",
    "GET me",
    "GET version",
    "GET library?also=readable&limit=200",
    "GET library?need=true&limit=200",
  );
});
