// How the web library's speed changes with its size. Run by hand, not by CI (from client/e2e, with cadenza-bench built):
//   node src/perf/librarySize.ts <cadenza-bench> <artifacts> [sqlite|postgres] [runs] [phone|desktop]
// DIR=<folder> keeps the library there and uses the one that is there; PROFILE=<file> keeps the processor profile of the
// long scroll.
// Prints one line of JSON for each profile: the middle run of each number.
import { spawn } from "node:child_process";
import { once } from "node:events";
import { writeFile } from "node:fs/promises";
import { createInterface } from "node:readline";
import { chromium, type Browser, type CDPSession, type Page } from "@playwright/test";

const [bin, artifacts = "2000", engine = "sqlite", runs = "3", only] = process.argv.slice(2);
if (!bin) throw new Error("usage: librarySize.ts <cadenza-bench> <artifacts> [sqlite|postgres] [runs] [phone|desktop]");

/** The phone: DevTools' own "Slow 4G", and a processor five times slower. */
const PROFILES = {
  phone: { width: 412, height: 915, mobile: true, cpu: 5, net: { latency: 562.5, downloadThroughput: 180_000, uploadThroughput: 84_375 } },
  desktop: { width: 1280, height: 800, mobile: false, cpu: 1, net: undefined },
};
type Profile = (typeof PROFILES)[keyof typeof PROFILES];
const SCROLL_MS = 60_000;
const ROW = '.lib-list[aria-busy="false"] .lrow';

interface Where {
  url: string;
  password: string;
  statements: string;
}
interface Traced {
  SQL: string;
  Count: number;
  Took: number;
}

/** Runs in the page: the time from an event to the frame that shows its answer. */
function watch({ selector, event, name }: { selector: string; event: string; name: string }) {
  const start = (time: number) => {
    const check = () => {
      if (!document.querySelector<HTMLElement>(selector)?.offsetHeight) return void requestAnimationFrame(check);
      requestAnimationFrame(() => performance.measure(name, { start: time }));
    };
    requestAnimationFrame(check);
  };
  if (event) addEventListener(event, (e) => start(e.timeStamp), { capture: true, once: true });
  else start(0);
}

/** Scrolls half a window each frame to the end, or for as long as it may. */
function scrollDown(limit: number) {
  return new Promise<{ longest: number; dropped: number; frames: number; rows: number; end: boolean; ms: number }>((done) => {
    const from = performance.now();
    let [last, longest, dropped, frames, still] = [from, 0, 0, 0, from];
    let height = 0;
    const step = (now: number) => {
      const gap = now - last;
      last = now;
      frames++;
      longest = Math.max(longest, gap);
      dropped += Math.max(0, Math.round(gap / (1000 / 60)) - 1);
      const root = document.documentElement;
      if (root.scrollHeight !== height || root.scrollTop + innerHeight < height - 2) still = now;
      height = root.scrollHeight;
      scrollBy({ top: innerHeight / 2, behavior: "instant" });
      const end = now - still > 3000;
      if (end || now - from > limit) {
        return done({ longest, dropped, frames, rows: document.querySelectorAll(".lrow").length, end, ms: now - from });
      }
      requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  });
}

async function measured(page: Page, name: string): Promise<number> {
  const got = await page.waitForFunction((n) => performance.getEntriesByName(n, "measure")[0]?.duration ?? 0, name, { timeout: 60_000 });
  return got.jsonValue();
}

/** The processor time of the page's own process, in ms. */
async function cpu(browser: CDPSession): Promise<number> {
  const { processInfo } = await browser.send("SystemInfo.getProcessInfo");
  return processInfo.filter((p) => p.type === "renderer").reduce((n, p) => n + p.cpuTime * 1000, 0);
}

const statements = async (where: Where) => (await (await fetch(where.statements)).json()) as Traced[];

/** One page of the library by itself: its statements, their time and the server's answer. */
async function pageAlone(where: Where, token: string, query: string) {
  const ask = () => fetch(`${where.url}/api/v1/library?originals=true&limit=50${query}`, { headers: { Authorization: `Bearer ${token}` } });
  await ask();
  await statements(where);
  const from = performance.now();
  const page = (await (await ask()).json()) as { next?: string };
  const ms = performance.now() - from;
  const sql = await statements(where);
  return { ms, statements: sql.reduce((n, s) => n + s.Count, 0), sqlMs: sql.reduce((n, s) => n + s.Took, 0) / 1e6, next: page.next };
}

/** The page of one run, with what counts its requests and what it found so far. */
interface Run {
  page: Page;
  cdp: CDPSession;
  where: Where;
  mobile: boolean;
  out: Record<string, number>;
}

/** Counts the page's requests and their bytes on the wire. */
function counted(cdp: CDPSession) {
  const net = { requests: 0, bytes: 0, api: 0, apiBytes: 0 };
  const apis = new Set<string>();
  cdp.on("Network.requestWillBeSent", (e) => {
    net.requests++;
    if (!e.request.url.includes("/api/v1/")) return;
    net.api++;
    apis.add(e.requestId);
  });
  cdp.on("Network.loadingFinished", (e) => {
    net.bytes += e.encodedDataLength;
    if (apis.has(e.requestId)) net.apiBytes += e.encodedDataLength;
  });
  return net;
}

async function firstLoad({ page, where, out }: Run) {
  await statements(where);
  await page.addInitScript(watch, { selector: ROW, event: "", name: "firstRow" });
  await page.goto(where.url, { waitUntil: "commit" });
  out["load.firstRow"] = await measured(page, "firstRow");
  const sql = await statements(where);
  out["load.statements"] = sql.reduce((n, s) => n + s.Count, 0);
  out["load.sqlMs"] = sql.reduce((n, s) => n + s.Took, 0) / 1e6;
}

/** Opens a row, and comes back to the list. */
async function openAndBack({ page, out }: Run, name: string, which: "first" | "last") {
  await page.evaluate(watch, { selector: ".post-body > *, .note-page .cm-content, .file-view", event: "click", name });
  await page.locator(".lrow a.row")[which]().click();
  out[`${name}.answer`] = await measured(page, name);
  await page.evaluate(watch, { selector: ".lib-main .lrow", event: "popstate", name: `${name}.back` });
  await page.goBack({ waitUntil: "commit" });
  out[`${name}.back`] = await measured(page, `${name}.back`);
}

/** A search, a letter each 120 ms. */
async function search({ page, out }: Run) {
  await page.evaluate(() => {
    scrollTo(0, 0);
    new PerformanceObserver((l) => {
      for (const e of l.getEntries()) {
        const worst = (performance.getEntriesByName("key", "mark")[0] as PerformanceMark | undefined)?.detail ?? 0;
        if (e.duration <= worst || e.name !== "keydown") continue;
        performance.clearMarks("key");
        performance.mark("key", { detail: e.duration });
      }
    }).observe({ type: "event", durationThreshold: 16 } as PerformanceObserverInit);
  });
  await page.getByRole("searchbox").first().pressSequentially("checkou", { delay: 120 });
  await page.evaluate(watch, { selector: ROW, event: "input", name: "search" });
  await page.keyboard.type("t");
  out["search.answer"] = await measured(page, "search");
  await page.waitForTimeout(500);
  out["search.worstKey"] = await page.evaluate(
    () => (performance.getEntriesByName("key", "mark")[0] as PerformanceMark | undefined)?.detail ?? 0,
  );
}

/** One list of every row: what agents made, down to its end. */
async function onlyAgents({ page, mobile }: Run) {
  await page.getByRole("searchbox").first().fill("");
  await page.waitForTimeout(mobile ? 3000 : 1000);
  await page.locator(".fbtn:enabled").click();
  await page.getByRole("menuitemradio", { name: "From agents" }).click();
  await page.keyboard.press("Escape");
  await page.locator(".fbtn.on").waitFor();
  await page.locator(ROW).first().waitFor();
}

async function longScroll({ page, cdp, out }: Run) {
  if (process.env.PROFILE) {
    await cdp.send("Profiler.enable");
    await cdp.send("Profiler.start");
  }
  const flat = await page.evaluate(scrollDown, SCROLL_MS);
  if (process.env.PROFILE) await writeFile(process.env.PROFILE, JSON.stringify((await cdp.send("Profiler.stop")).profile));
  for (const [k, v] of Object.entries(flat)) out[`scroll.${k}`] = Number(v);
}

async function serverAlone(where: Where, token: string, out: Record<string, number>) {
  const first = await pageAlone(where, token, "");
  const second = first.next && (await pageAlone(where, token, `&cursor=${encodeURIComponent(first.next)}`));
  const found = await pageAlone(where, token, "&q=checkout");
  for (const [name, one] of Object.entries({ first, second, found })) {
    if (one) for (const k of ["ms", "statements", "sqlMs"] as const) out[`server.${name}.${k}`] = one[k];
  }
}

async function oneRun(browser: Browser, p: Profile, where: Where, token: string) {
  const context = await browser.newContext({
    viewport: { width: p.width, height: p.height },
    isMobile: p.mobile,
    hasTouch: p.mobile,
    serviceWorkers: "block",
  });
  await context.addCookies([{ name: "cadenza_session", value: token, url: where.url }]);
  await context.addInitScript(() => localStorage.setItem("cadenza.signedIn", "1"));
  const page = await context.newPage();
  const cdp = await context.newCDPSession(page);
  const all = await browser.newBrowserCDPSession();
  await cdp.send("Network.enable");
  if (p.net) await cdp.send("Network.emulateNetworkConditions", { offline: false, ...p.net });
  if (p.cpu > 1) await cdp.send("Emulation.setCPUThrottlingRate", { rate: p.cpu });
  const net = counted(cdp);
  const out: Record<string, number> = {};
  /** Does a step and notes its requests and processor time under the step's name. */
  const step = async (name: string, f: () => Promise<void>) => {
    const [had, used] = [{ ...net }, await cpu(all)];
    await f();
    out[`${name}.cpu`] = (await cpu(all)) - used;
    for (const [k, v] of Object.entries(net)) out[`${name}.${k}`] = v - had[k as keyof typeof had];
  };
  const run: Run = { page, cdp, where, mobile: p.mobile, out };
  try {
    await serverAlone(where, token, out);
    await step("load", () => firstLoad(run));
    // At once, as a finger does it.
    await step("tap", () => openAndBack(run, "tap", "first"));
    await page.waitForTimeout(p.mobile ? 4000 : 1500);
    // The list as it opens: five rows a heading.
    out["plain.longest"] = (await page.evaluate(scrollDown, 10_000)).longest;
    await step("search", () => search(run));
    await onlyAgents(run);
    await step("scroll", () => longScroll(run));
    await step("open", () => openAndBack(run, "open", "last"));
  } finally {
    await context.close();
  }
  return out;
}

function middle(all: Record<string, number>[]): Record<string, number> {
  const mid = (k: string) => all.map((r) => r[k] ?? 0).toSorted((a, b) => a - b)[Math.floor(all.length / 2)] ?? 0;
  return Object.fromEntries(Object.keys(all[0] ?? {}).map((k) => [k, Math.round(mid(k) * 10) / 10]));
}

const server = spawn(bin, ["serve", "--artifacts", artifacts, "--engine", engine, ...(process.env.DIR ? ["--dir", process.env.DIR] : [])], {
  stdio: ["ignore", "pipe", "inherit"],
});
const closed = once(server, "close");
try {
  const { value } = await createInterface({ input: server.stdout })[Symbol.asyncIterator]().next();
  const where = JSON.parse(value as string) as Where;
  const signIn = await fetch(`${where.url}/api/v1/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ password: where.password }),
  });
  const { token } = (await signIn.json()) as { token?: string };
  if (!token) throw new Error("no sign-in");
  const browser = await chromium.launch();
  try {
    for (const [name, p] of Object.entries(PROFILES)) {
      if (only && only !== name) continue;
      const got = [];
      for (let i = 0; i < Number(runs); i++) got.push(await oneRun(browser, p, where, token));
      console.log(JSON.stringify({ artifacts, engine, profile: name, middle: middle(got), runs: got }));
    }
  } finally {
    await browser.close();
  }
} finally {
  server.kill("SIGINT");
  await closed;
}
