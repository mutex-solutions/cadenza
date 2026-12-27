// One form open in two tabs over plain http, as from a server at home: the browser has no locks there.
import { chromium, type Page } from "@playwright/test";
import { emptyTest as test, expect } from "../src/fixtures.ts";
import { sessionCookie } from "../src/owner.ts";

const summary = (page: Page) => page.getByRole("textbox", { name: "Summary" });
const title = (page: Page) => page.locator("#new-title");

for (const host of ["station.test", "localhost"])
  test(`two tabs at http://${host} each keep their own words through a reload`, async ({ cadenza }) => {
    const browser = await chromium.launch({ args: ["--host-resolver-rules=MAP station.test 127.0.0.1", "--no-proxy-server"] });
    try {
      const url = cadenza.server.url.replace("127.0.0.1", host);
      const context = await browser.newContext({ baseURL: url });
      await context.addCookies([{ name: sessionCookie, value: cadenza.owner.token, url }]);
      const open = async () => {
        const page = await context.newPage();
        await page.goto("/templates/new/template/progress");
        await expect(title(page)).toBeEditable();
        return page;
      };
      const fill = async (page: Page, day: string) => {
        await title(page).fill(`Tàu đi Huế · ${day}`);
        await summary(page).fill(day);
      };
      const has = async (page: Page, day: string) => {
        await expect(title(page)).toHaveValue(day && `Tàu đi Huế · ${day}`);
        await expect(summary(page)).toHaveValue(day);
      };

      const a = await open();
      expect(await a.evaluate(() => !!(navigator as Partial<Navigator>).locks)).toBe(host === "localhost");
      await fill(a, "Thứ Bảy");
      const b = await open();
      await has(b, "");
      await fill(b, "Chủ Nhật");
      for (let i = 0; i < 2; i++) {
        await a.reload();
        await has(a, "Thứ Bảy");
        await b.reload();
        await has(b, "Chủ Nhật");
      }
      // A closed tab leaves its words to the next one, and those of the open one stay its own.
      await b.close({ runBeforeUnload: true });
      await expect.poll(() => context.pages().length).toBe(1);
      const c = await open();
      await has(c, "Chủ Nhật");
      await a.reload();
      await has(a, "Thứ Bảy");
    } finally {
      await browser.close();
    }
  });
