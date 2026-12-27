import { devices, expect, type Browser, type BrowserContext, type BrowserContextOptions, type Locator } from "@playwright/test";
import { App } from "../app.ts";
import { canvasText, expectSaved } from "../canvas.ts";
import type { Cadenza } from "../fixtures.ts";
import { sessionCookie, signInOwner, type Owner } from "../owner.ts";

const looks = {
  laptop: { viewport: { width: 1280, height: 800 } },
  phone: { ...devices["Pixel 7"] },
} as const;

/** One browser of the owner's: its own window, storage and sign-in, so it shares nothing with the others but the server. */
export class Device extends App {
  private constructor(
    readonly context: BrowserContext,
    page: ConstructorParameters<typeof App>[0],
    cadenza: Cadenza,
    /** The owner as this device is signed in. */
    readonly owner: Owner,
  ) {
    super(page, cadenza);
  }

  static async open(browser: Browser, cadenza: Cadenza, look: keyof typeof looks): Promise<Device> {
    return Device.of(browser, cadenza, look, await signInOwner(cadenza.server.url));
  }

  /** The same for any account, signed in already. */
  static async of(
    browser: Browser,
    cadenza: Cadenza,
    look: keyof typeof looks,
    owner: Owner,
    more: BrowserContextOptions = {},
  ): Promise<Device> {
    // With touch on, Playwright's Firefox sends a mouse without the pointer events a drawing listens to.
    const touch = browser.browserType().name() === "firefox" ? { hasTouch: false } : {};
    const context = await browser.newContext({ ...looks[look], ...touch, ...more, baseURL: cadenza.server.url });
    await context.addCookies([{ name: sessionCookie, value: owner.token, url: cadenza.server.url }]);
    return new Device(context, await context.newPage(), cadenza, owner);
  }

  /** Opens an artifact by its id and waits until it shows. */
  async read(id: string): Promise<void> {
    await this.page.goto(`/a/${encodeURIComponent(id)}`);
    await this.page.getByRole("heading", { level: 1 }).first().waitFor();
  }

  /** Opens the page a canvas is written on. */
  async edit(id: string): Promise<void> {
    await this.read(id);
    await this.page.getByRole("button", { name: "Edit", exact: true }).click();
    await expect(this.text).toBeVisible();
  }

  /** Adds a line at the end, or replaces the text under the title, and waits until the server has it. */
  async write(line: string, how: "add" | "replace" = "add"): Promise<void> {
    await this.type(line, how);
    await expectSaved(this.page);
  }

  /** The same without waiting for the server. */
  async type(line: string, how: "add" | "replace" = "add"): Promise<void> {
    await this.text.click();
    await this.page.keyboard.press("ControlOrMeta+End");
    if (how === "replace") {
      // Everything but the first line, which is the title.
      await this.page.keyboard.press("ControlOrMeta+Shift+Home");
      await this.page.keyboard.press("Shift+ArrowDown");
      await this.page.keyboard.insertText(line);
    } else await this.page.keyboard.insertText(`\n\n${line}`);
  }

  /** Goes back to the page readers see; the server keeps a version on the way. */
  async leave(text: string): Promise<void> {
    await this.page.getByRole("button", { name: /Back/ }).click();
    await expect(this.text).toHaveCount(0);
    await expect(this.artifact.getByText(text)).toBeVisible();
  }

  get text(): Locator {
    return canvasText(this.page);
  }

  /** Counts page loads from now on: what shows without one came over the live connection. */
  loads(): () => number {
    let n = 0;
    this.page.on("load", () => n++);
    return () => n;
  }
}
