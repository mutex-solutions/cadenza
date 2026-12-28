import { expect, type Frame, type Page } from "@playwright/test";

/** Counts what the browser says of frames that load. Call it before the page is opened. */
export async function countLoads(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const seen = { frameLoads: 0 };
    Object.assign(window, { seen });
    document.addEventListener("load", (e) => e.target instanceof HTMLIFrameElement && seen.frameLoads++, true);
  });
}

/** Has a web page go to a place in itself. WebKit then says that its frame loaded, a moment later: this waits for it. */
export async function toPlace(host: Frame, browserName: string, go: () => Promise<unknown>): Promise<void> {
  const loads = () => host.evaluate(() => (window as unknown as { seen: { frameLoads: number } }).seen.frameLoads);
  const before = await loads();
  await go();
  if (browserName === "webkit") await expect.poll(loads).toBe(before + 1);
}
