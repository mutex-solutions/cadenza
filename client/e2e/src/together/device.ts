import { devices, expect, type Browser, type BrowserContext, type Locator } from "@playwright/test";
import { App } from "../app.ts";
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
    const owner = await signInOwner(cadenza.server.url);
    const context = await browser.newContext({ ...looks[look], baseURL: cadenza.server.url });
    await context.addCookies([{ name: sessionCookie, value: owner.token, url: cadenza.server.url }]);
    return new Device(context, await context.newPage(), cadenza, owner);
  }

  /** Opens an artifact by its id and waits until it shows. */
  async read(id: string): Promise<void> {
    await this.page.goto(`/a/${encodeURIComponent(id)}`);
    await this.page.getByRole("heading", { level: 1 }).first().waitFor();
  }

  /** Opens the editor of a canvas. */
  async edit(id: string): Promise<void> {
    await this.read(id);
    await this.page.getByRole("button", { name: "Edit", exact: true }).click();
    // The box shows before its text has come.
    await expect(this.body).toBeEnabled();
  }

  /** Presses Publish and waits for the page readers see: the editor's own box holds the same words before. */
  async publish(text: string): Promise<void> {
    await this.page.getByRole("button", { name: "Publish", exact: true }).click();
    await expect(this.body).toHaveCount(0);
    await expect(this.artifact.getByText(text)).toBeVisible();
  }

  get body(): Locator {
    return this.page.getByRole("textbox", { name: "Body" });
  }

  /** The three ways out when another device's text is there. */
  get choices(): Locator {
    return this.page.getByRole("group", { name: /also changed in another tab or on another device/ });
  }

  /** Counts page loads from now on: what shows without one came over the live connection. */
  loads(): () => number {
    let n = 0;
    this.page.on("load", () => n++);
    return () => n;
  }
}
