// The phone's viewer page loaded again, as PostWebView does for a picture kept elsewhere: the reader's place stays. A switch
// between light and dark doesn't load it again; phone-viewer.spec.ts has that, with pages, Contents and open parts.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { fromHost, jsCall, type HostPost } from "../../../apps/mobile/src/lib/bridge.ts";
import { buildHostHtml } from "../../../apps/mobile/src/lib/hostHtml.ts";
import { e2eDir } from "../paths.ts";

const ORIGIN = "https://cadenza.test";
const viewerJs = readFileSync(join(e2eDir, "../packages/viewer/dist/viewer.js"), "utf8");

for (const [from, to] of [
  ["light", "dark"],
  ["dark", "light"],
] as const)
  test(`loaded again, ${from} to ${to}, keeps the text and the reader's place`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    let theme: "light" | "dark" = from;
    let height = 0;
    let readies = 0;
    await page.exposeFunction("toApp", async (raw: string) => {
      const m = fromHost(raw, "k");
      if (m?.type === "ready") readies++;
      if (m?.type === "height") {
        await page.locator("#web").evaluate((el, px) => (el.style.height = `${px}px`), m.px);
        height = m.px;
      }
    });
    await page.addInitScript(() =>
      Object.assign(window, { ReactNativeWebView: { postMessage: (window as unknown as { toApp: unknown }).toApp } }),
    );
    await page.route(`${ORIGIN}/**`, (r) => {
      const { pathname } = new URL(r.request().url());
      if (pathname === "/app")
        return r.fulfill({
          contentType: "text/html",
          body: '<body style="margin:0"><iframe id="web" src="/" style="display:block;width:100%;height:160px;border:0"></iframe>',
        });
      if (pathname === "/viewer/viewer.js") return r.fulfill({ contentType: "text/javascript", body: viewerJs });
      return r.fulfill({ contentType: "text/html", body: buildHostHtml({ serverUrl: ORIGIN, theme, key: "k", nonce: "n1" }) });
    });
    const summary_html = Array.from({ length: 80 }, (_, i) => `<p>Bước ${i + 1}: việc phải làm trước Tết</p>`).join("");
    const posts: HostPost[] = [{ id: "p1", title: "Kế hoạch", summary_html, attachments: [] }];
    const call = async (js: string) =>
      page
        .frames()
        .find((f) => f.url() === `${ORIGIN}/`)!
        .evaluate(js);
    await page.goto(`${ORIGIN}/app`);
    await expect.poll(() => readies).toBe(1);
    await call(jsCall("render", posts));
    await expect.poll(() => height).toBeGreaterThan(1500);
    await page.evaluate(() => window.scrollTo(0, 1200));
    expect(await page.evaluate(() => window.scrollY), "the reader's place before the switch").toBe(1200);
    theme = to;
    // The app loads it anew: the page itself goes nowhere, not even to its own address.
    await page.locator("#web").evaluate((el) => el.replaceWith(el.cloneNode()));
    await expect.poll(() => readies).toBe(2);
    height = 0;
    await call(jsCall("render", posts));
    await expect(page.frameLocator("#web").getByText("Bước 40:")).toBeVisible();
    await expect.poll(() => height).toBeGreaterThan(1500);
    expect(await page.evaluate(() => window.scrollY)).toBe(1200);
  });
