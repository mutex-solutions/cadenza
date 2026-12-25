// How tall a web page is drawn: as tall as what it shows, to the pixel, also when that changes; a body with a height
// of its own; a page nearly as tall as its place; links to a place in the page; a pop-up over the whole window.
import { expect, test } from "@playwright/test";
import { Host, LIGHT, DARK, screenPart } from "./web-page-host.ts";

const TALL = "<p>Báo cáo chuyển đổi thanh toán quý 4.</p>".repeat(120);

for (const kind of ["web", "public"] as const)
  test.describe(`${kind}: heights`, () => {
    test("a page that gets a little shorter or taller is followed to the pixel, with no room left under it", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["sized.html"] = '<!doctype html><p>Above</p><div id="part" style="height:300px">Part</div><p>Below</p>';
      const exact = async () => {
        const [box, end] = [await host.box(), await host.agent().evaluate(() => document.documentElement.getBoundingClientRect().bottom)];
        return Math.abs(box.height - Math.ceil(end));
      };
      // Each change on a page whose height is quiet: one that changes again at once may keep a little room.
      for (const change of [-13, -3, 3, -40]) {
        await page.unrouteAll();
        await host.open(["sized"], LIGHT);
        expect(await exact()).toBeLessThanOrEqual(1);
        const first = (await host.box()).height;
        await host.agent().evaluate((px) => (document.getElementById("part")!.style.height = `${px}px`), 300 + change);
        await expect.poll(async () => Math.round((await host.box()).height - first), { message: `by ${change}` }).toBe(change);
        expect(await exact()).toBeLessThanOrEqual(1);
        for (const button of await page.locator(".cz-fullscreen-btn").all()) await expect(button).toBeHidden();
      }
    });

    test("a body with a height of its own gets that height, and no Full screen", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["poster.html"] = '<!doctype html><body style="margin:0;height:3000px"><h1>Report</h1>';
      await host.open(["poster"], DARK);
      // The heading's margin stands above the body.
      await expect.poll(async () => (await host.box()).height).toBeGreaterThanOrEqual(3000);
      expect((await host.box()).height).toBeLessThan(3040);
      await expect(page.getByRole("button", { name: "Full screen" })).toBeHidden();
    });

    test("a page nearly as tall as its place keeps it and is no screen of its own", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["nearly.html"] = '<!doctype html><body style="margin:0"><div style="height:98vh">Nearly</div>';
      await host.open(["nearly", "plan-badges"], LIGHT);
      expect(Math.round((await host.box()).height)).toBe(screenPart());
      const buttons = page.locator(".cz-fullscreen-btn");
      await expect(buttons).toHaveCount(2);
      for (const button of await buttons.all()) await expect(button).toBeHidden();
    });

    test("a link to a place inside a long page takes the reader there", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["contents.html"] = `<!doctype html><a href="#part">Go to the part</a>${TALL}<h2 id="part">The part</h2>${TALL}`;
      await host.open(["contents"], LIGHT);
      await host.agent().locator("a").click();
      await expect(host.agent().locator("#part")).toBeInViewport();
      // Only the reader's own tap moves the post.
      await page.evaluate(() => scrollTo(0, 0));
      await host.agent().locator("a").dispatchEvent("click");
      expect(await page.evaluate(() => scrollY)).toBe(0);
    });

    test("a long report whose body asks for the window's height is drawn whole, and so is a short one", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["min.html"] = `<!doctype html><style>body{min-height:100vh}</style><h1>Report</h1>${TALL}`;
      host.extra["short.html"] = "<!doctype html><style>body{min-height:100vh}</style><h1>Report</h1><p>Short</p>";
      await host.open(["min", "follows-frame", "short"], LIGHT);
      // All of it can be seen, and nothing scrolls inside.
      const last = () =>
        host.agent().evaluate(() => [document.body.lastElementChild!.getBoundingClientRect().bottom <= innerHeight, scrollY]);
      await expect.poll(last).toEqual([true, 0]);
      expect((await host.box()).height).toBeGreaterThan(2000);
      await expect.poll(async () => Math.abs((await host.box()).height - (await host.inside()).need)).toBeLessThan(40);
      // The short ones keep the place they were first given: only what is around the body sticks out, and nothing
      // scrolls. Their rules stand as their authors wrote them.
      for (const [n, selector] of [
        [1, ".hero"],
        [2, "body"],
      ] as const) {
        expect(Math.round((await host.box(n)).height)).toBe(screenPart());
        expect(await host.agent(n).evaluate((s) => [getComputedStyle(document.querySelector(s)!).minHeight, scrollY], selector)).toEqual([
          `${screenPart()}px`,
          0,
        ]);
        expect(await host.agent(n).evaluate(() => getComputedStyle(document.documentElement).overflowY)).toBe("hidden");
      }
      for (const button of await page.locator(".cz-fullscreen-btn").all()) await expect(button).toBeHidden();
    });

    test("a page with a pop-up over its whole window keeps the height of the screen part and offers Full screen", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["popup.html"] =
        `<!doctype html><style>.veil{position:fixed;inset:0;background:rgba(0,0,0,.5);display:none}</style>${TALL}<div class="veil"><p>Sure?</p></div>`;
      await host.open(["popup"], LIGHT);
      expect(Math.round((await host.box()).height)).toBe(screenPart());
      await expect(page.getByRole("button", { name: "Full screen", exact: true })).toBeVisible();
      expect((await host.inside()).fits).toBe(false);
    });
  });
