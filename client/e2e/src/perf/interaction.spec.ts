// A cold library visit followed by real interactions against the same seeded source.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test } from "../ui/world.ts";
import { atRest, measureRender, percentiles } from "./timing.ts";

const runs = 100;
const budgets = {
  library: { p95: 850, p99: 1050 },
  search: { p95: 650, p99: 800 },
  artifact: { p95: 850, p99: 1050 },
  version: { p95: 75, p99: 100 },
  share: { p95: 150, p99: 200 },
  settings: { p95: 75, p99: 100 },
};

type Interaction = keyof typeof budgets;

async function duration(page: Page, name: Interaction) {
  const result = await page.waitForFunction((key) => performance.getEntriesByName(key, "measure")[0]?.duration ?? 0, name, {
    timeout: 10_000,
  });
  return result.jsonValue();
}

async function visit(page: Page, url: string, id: string) {
  await page.addInitScript(measureRender, { name: "library", selector: '.lrow a[href^="/a/"]' });
  await page.goto(url);
  const library = await duration(page, "library");

  const link = `a[href="/a/${id}"]`;
  await page.evaluate(measureRender, { name: "search", selector: `.lib-list[aria-busy="false"] ${link}` });
  await page.getByRole("searchbox").pressSequentially("header");
  const search = await duration(page, "search");

  await page.evaluate(measureRender, { name: "artifact", selector: ".post-body > *" });
  await page.locator(link).click();
  const artifact = await duration(page, "artifact");

  await page.evaluate(measureRender, { name: "version", selector: ".post-replies" });
  await page.getByRole("tab", { name: /^Version 1(?: ·|$)/ }).click();
  const version = await duration(page, "version");

  await page.getByRole("main").getByRole("button", { name: "More", exact: true }).click();
  // This server is for one person: Share says so, where it would ask for people on another one.
  await page.evaluate(measureRender, { name: "share", selector: ".share-sheet .dlg-hint" });
  await page.getByRole("menuitem", { name: /^Share/ }).click();
  const share = await duration(page, "share");

  await page.goto(`${url}/settings`);
  // From one page of Settings to another, once the first has come to rest: it can be clicked long before.
  await page.waitForFunction(atRest, undefined, { polling: 50, timeout: 10_000 });
  await page.evaluate(measureRender, { name: "settings", selector: "#set-machines + ul .set-ink" });
  await page.locator('nav a[href="/settings/clients"]').click();
  const settings = await duration(page, "settings");
  return { library, search, artifact, version, share, settings };
}

for (const width of [1280, 412]) {
  test(`${width}px, 4x CPU slowdown`, async ({ browser, dense }) => {
    const samples = [];
    for (let i = 0; i < runs; i++) {
      const page = await browser.newPage({
        viewport: { width, height: width === 412 ? 915 : 800 },
        isMobile: width === 412,
        hasTouch: width === 412,
      });
      try {
        const session = await page.context().newCDPSession(page);
        await session.send("Emulation.setCPUThrottlingRate", { rate: 4 });
        await page.context().addCookies([{ name: sessionCookie, value: dense.token, url: dense.url }]);
        samples.push(await visit(page, dense.url, dense.ids.rounds!));
      } finally {
        await page.close();
      }
    }
    for (const name of Object.keys(budgets) as Interaction[]) {
      const stats = percentiles(samples.map((sample) => sample[name]));
      console.log(`${width}px ${name} n=${runs} (ms) p50=${stats.p50.toFixed(1)} p95=${stats.p95.toFixed(1)} p99=${stats.p99.toFixed(1)}`);
      for (const p of ["p95", "p99"] as const) {
        expect.soft(stats[p], `${width}px ${name} ${p} (ms)`).toBeLessThanOrEqual(budgets[name][p]);
      }
    }
  });
}
