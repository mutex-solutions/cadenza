// Signing out while the server is away, where the page can't read the session's cookie: WebKit at a bare IPv6 address,
// and every browser when the web app and the API have a host each. Nothing of the account shows from then on, in any
// tab, also after the browser was closed, and the server ends the session once it answers.
import { mkdtemp, rm } from "node:fs/promises";
import { join } from "node:path";
import { expect, test, type BrowserContext, type BrowserType, type Page } from "@playwright/test";
import { keepFromCrashing } from "../src/firefox.ts";
import { hostNamesHere } from "../src/hostNames.ts";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { scratchDir } from "../src/paths.ts";
import { startServer } from "../src/server.ts";
import { startSplit } from "../src/split.ts";

interface Place {
  /** Where the browser opens the app. */
  web: string;
  /** The API as this test reaches it. */
  apiLocal: string;
  /** What the browser needs to find the hosts. */
  proxy?: { server: string };
  log(): string;
  outage(during: () => Promise<void>): Promise<void>;
  stop(): Promise<void>;
}

const places: Record<string, (engine: string) => Promise<Place>> = {
  "a bare IPv6 address": async () => {
    const server = await startServer({}, "[::1]");
    return { ...server, web: server.url, apiLocal: server.url };
  },
  "the API on another host": async (engine) => {
    if (engine !== "webkit") return startSplit();
    const names = await hostNamesHere();
    const stack = await startSplit({ api: "api.example.com", web: "app.example.com" });
    const stop = async () => {
      await stack.stop();
      await names.stop();
    };
    return { ...stack, proxy: { server: names.server }, stop };
  },
};

/** One browser on its own profile, which can be closed and opened again. */
class Browser {
  private ctx?: BrowserContext;
  private constructor(
    private readonly type: BrowserType,
    private readonly place: Place,
    private readonly launch: object,
    private readonly dir: string,
  ) {}

  static async open(type: BrowserType, place: Place, launch: object = {}): Promise<Browser> {
    const browser = new Browser(type, place, launch, await mkdtemp(join(scratchDir, "profile-")));
    await browser.start();
    return browser;
  }

  get context(): BrowserContext {
    if (!this.ctx) throw new Error("the browser is closed");
    return this.ctx;
  }

  private async start() {
    const size = { viewport: { width: 1280, height: 800 } };
    this.ctx = await this.type.launchPersistentContext(this.dir, { ...this.launch, ...size, proxy: this.place.proxy });
    await keepFromCrashing(this.ctx);
  }

  async restart() {
    await this.context.close();
    await this.start();
  }

  async close() {
    await this.ctx?.close();
    await rm(this.dir, { recursive: true, force: true });
  }

  /** A new tab with the app; while the server is away the browser may have no page to show. */
  async tab(): Promise<Page> {
    const page = await this.context.newPage();
    await page.goto(this.place.web).catch(() => undefined);
    return page;
  }

  /** Whether the server still takes the session this browser holds now, asked whenever it is called. */
  async session(): Promise<() => Promise<number>> {
    const value = (await this.context.cookies()).find((c) => c.name === sessionCookie)?.value;
    if (!value) throw new Error("the browser has no session");
    const headers = { Cookie: `${sessionCookie}=${value}` };
    return () => fetch(`${this.place.apiLocal}/api/v1/me`, { headers }).then((r) => r.status);
  }
}

const inside = (page: Page) => page.getByRole("link", { name: "Skip to content" });
const signInPage = (page: Page) => page.getByRole("heading", { name: /^Sign in/ });

/** Signs in with the password, once the form is there. */
async function signIn(page: Page): Promise<void> {
  const password = page.getByLabel("Password");
  const unfold = page.getByRole("button", { name: /password/i });
  await expect(password.or(unfold).first()).toBeVisible({ timeout: 15_000 });
  if (!(await password.isVisible())) await unfold.first().click();
  await password.fill("e2e owner password, not a secret");
  await page.getByRole("button", { name: "Sign in with the password" }).click();
  // A public server asks for the @name once.
  const later = page.getByRole("button", { name: "Not now", exact: true });
  await expect(inside(page).or(later).first()).toBeAttached({ timeout: 15_000 });
  if (await later.isVisible()) await later.click();
  await expect(inside(page)).toBeAttached({ timeout: 15_000 });
}

/** The button that signs out, on a page that has loaded whole. */
async function signOutButton(page: Page, web: string) {
  await page.goto(`${web}/settings/account`);
  const button = page.getByRole("button", { name: "Sign out", exact: true }).first();
  await expect(button).toBeVisible();
  await page.waitForLoadState("load");
  return button;
}

/** The addresses of pages that showed the app behind the sign-in, even for a moment, from now on. */
async function watch(context: BrowserContext, shown: string[]): Promise<void> {
  await context.exposeBinding("appShown", ({ page }) => void shown.push(page.url()));
  await context.addInitScript(() => {
    const look = () => {
      // The first link of every screen behind the sign-in.
      if ([...document.querySelectorAll("a")].some((a) => a.textContent === "Skip to content"))
        (window as unknown as { appShown(): void }).appShown();
    };
    new MutationObserver(look).observe(document, { childList: true, subtree: true });
  });
}

for (const [where, start] of Object.entries(places)) {
  test(`a sign-out the server missed holds in every tab and after a restart: ${where}`, async ({ playwright, browserName }, info) => {
    test.setTimeout(90_000);
    const place = await start(browserName);
    let browser: Browser | undefined;
    try {
      await signInOwner(place.apiLocal, place.log());
      browser = await Browser.open(playwright[browserName], place, info.project.use.launchOptions);
      const page = await browser.tab();
      await signIn(page);
      const other = await browser.tab();
      await expect(inside(other)).toBeAttached({ timeout: 15_000 });
      const out = await signOutButton(page, place.web);
      const session = await browser.session();
      expect(await session()).toBe(200);

      const shown: string[] = [];
      const settled = async (tab: Page) => {
        // Long enough for a page to ask the server and to draw what it kept.
        await tab.waitForTimeout(500);
        await expect(inside(tab)).toHaveCount(0);
      };
      await place.outage(async () => {
        await out.click();
        await expect(signInPage(page)).toBeVisible({ timeout: 15_000 });
        await expect(inside(other)).toHaveCount(0);
        await watch(browser!.context, shown);
        await page.goto(place.web).catch(() => undefined);
        await settled(page);
        await settled(await browser!.tab());
        await browser!.restart();
        await watch(browser!.context, shown);
        await settled(await browser!.tab());
      });
      const next = await browser.tab();
      await expect(signInPage(next).or(inside(next)).first()).toBeAttached({ timeout: 15_000 });
      expect(shown).toEqual([]);
      await expect.poll(session).toBe(401);
      await signIn(next);
      await next.reload();
      await expect(inside(next)).toBeAttached({ timeout: 15_000 });
    } finally {
      await browser?.close();
      await place.stop();
    }
  });

  test(`a page left at sign-in ends the session once the server answers, and lets somebody in: ${where}`, async ({
    playwright,
    browserName,
  }, info) => {
    test.setTimeout(60_000);
    const place = await start(browserName);
    let browser: Browser | undefined;
    try {
      await signInOwner(place.apiLocal, place.log());
      browser = await Browser.open(playwright[browserName], place, info.project.use.launchOptions);
      const page = await browser.tab();
      await signIn(page);
      const out = await signOutButton(page, place.web);
      const session = await browser.session();
      await place.outage(async () => {
        await out.click();
        await expect(signInPage(page)).toBeVisible({ timeout: 15_000 });
      });
      await expect.poll(session, { timeout: 15_000 }).toBe(401);
      await signIn(page);
    } finally {
      await browser?.close();
      await place.stop();
    }
  });
}
