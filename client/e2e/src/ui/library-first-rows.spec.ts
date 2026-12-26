// What the library needs before its first row shows, counted instead of timed, so it is the same on every machine:
// files, requests that wait for each other, and rows. src/perf measures the time.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test, type World } from "./world.ts";

// Every file and request goes over the network, and is seen here.
test.use({ serviceWorkers: "block" });

/** Each request takes at least this long, so those that wait for each other are told from those asked for together. */
const LATENCY_MS = 300;

interface Asked {
  url: string;
  start: number;
  end: number;
}
interface FirstRows {
  asked: Asked[];
  rows: number;
}
declare global {
  interface Window {
    firstRows?: FirstRows;
  }
}

/** Runs in the page: what had been asked for in the frame a row first shows, and how many rows there are then. */
function watch() {
  performance.setResourceTimingBufferSize(1000);
  const look = () => {
    const row = document.querySelector<HTMLElement>(".lib-main .lrow");
    if (!row?.offsetHeight) return requestAnimationFrame(look);
    const asked = performance.getEntriesByType("resource") as PerformanceResourceTiming[];
    window.firstRows = {
      asked: asked.map((e) => ({ url: e.name.replace(location.origin, ""), start: e.startTime, end: e.responseEnd })),
      rows: document.querySelectorAll(".lib-main .lrow").length,
    };
  };
  requestAnimationFrame(look);
}

async function open(page: Page, world: World): Promise<FirstRows> {
  await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  // As in a browser that was here before: the page learns there that it is signed in.
  await page.addInitScript(() => localStorage.setItem("cadenza.signedIn", localStorage.getItem("cadenza.signedIn") ?? "before"));
  await page.addInitScript(watch);
  const session = await page.context().newCDPSession(page);
  await session.send("Network.enable");
  await session.send("Network.emulateNetworkConditions", {
    offline: false,
    latency: LATENCY_MS,
    downloadThroughput: -1,
    uploadThroughput: -1,
  });
  await page.goto(world.url);
  const found = await page.waitForFunction(() => window.firstRows);
  return (await found.jsonValue())!;
}

/** The most requests that each began only when the one before had ended. */
function longestLine(asked: Asked[]): string[] {
  const lines = new Map<Asked, string[]>();
  for (const one of asked.toSorted((a, b) => a.start - b.start)) {
    const before = [...lines].filter(([a]) => a.end <= one.start).map(([, line]) => line);
    lines.set(one, [...(before.sort((a, b) => b.length - a.length)[0] ?? []), one.url]);
  }
  return [...lines.values()].sort((a, b) => b.length - a.length)[0] ?? [];
}

const scripts = (all: FirstRows) => all.asked.filter((a) => a.url.endsWith(".js")).map((a) => a.url);
const api = (all: FirstRows) => all.asked.filter((a) => a.url.startsWith("/api/")).map((a) => a.url);

for (const width of [412, 1280]) {
  test.describe(`${width} px`, () => {
    test.use({ viewport: { width, height: 915 } });

    test("the first row of a full library waits for little", async ({ page, dense }) => {
      const all = await open(page, dense);
      // config.js, start.js, the app and its runtime, eleven for the keyboard, and two for the device that waits above the rows.
      expect(scripts(all).length, scripts(all).join("\n")).toBeLessThanOrEqual(18);
      // The page's own scripts, what start.js asks for, what the app asks for then, and the file for that device.
      expect(longestLine(all.asked).length, longestLine(all.asked).join("\n")).toBeLessThanOrEqual(4);
      expect(new Set(api(all)).size, "nothing is asked for twice").toBe(api(all).length);
      expect(api(all).length, api(all).join("\n")).toBeLessThanOrEqual(9);
      expect(all.rows, "rows drawn").toBeLessThanOrEqual(25);
    });

    test("only what stands above the rows loads its file before them", async ({ page, world }) => {
      const files = scripts(await open(page, world));
      expect(files.filter((url) => /ShareRequests/.test(url))).toHaveLength(1);
      expect(files.filter((url) => /PasskeyBanner|DeviceWaits|AgentPublishNotice|LibraryMenuItems|RowMenu|registry/.test(url))).toEqual([]);
    });
  });
}
