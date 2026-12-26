// Open real seeded records and wait for their contents, not just the page shell.
import { join } from "node:path";
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { axeProblems } from "./axe.ts";
import { controlProblems, layoutProblems } from "./layout.ts";
import { test } from "./world.ts";

async function capture(page: Page, name: string) {
  const { outputDir } = test.info().project;
  const mode = await page.locator("html").getAttribute("data-mode");
  const file = `${page.viewportSize()!.width}-${mode}-${name}.png`;
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  await page.screenshot({ path: join(outputDir, file), fullPage: true, animations: "disabled", timeout: 30_000 });
  expect.soft([...(await page.evaluate(layoutProblems)), ...(await page.evaluate(controlProblems))], file).toEqual([]);
  expect.soft(await axeProblems(page), file).toEqual([]);
}

// The viewer only fetches a signed image URL when it scrolls into view.
async function captureVersion(page: Page, name: string) {
  const images = page.locator(".cz-body img");
  await expect(images).toHaveCount(2);
  for (const image of await images.all()) {
    await image.scrollIntoViewIfNeeded();
    await expect.poll(() => image.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);
  }
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: "instant" }));
  await capture(page, name);
}

async function settings(page: Page, url: string, empty: boolean) {
  const prefix = empty ? "empty-settings" : "settings";
  await page.goto(`${url}/settings`);
  await page.getByRole("heading", { name: "Settings", exact: true }).first().waitFor();
  const clients = page.getByText(empty ? /none paired|no CLIs/i : /^vm0$/).first();
  const links = page.locator('nav a[href^="/settings/"]');
  await clients.or(links.first()).first().waitFor();
  await page.locator(".set-hint.loading").waitFor({ state: "hidden" });
  await capture(page, prefix);
  const paths = await links.evaluateAll((items) => items.map((a) => (a as HTMLAnchorElement).pathname));
  for (const path of new Set(paths)) {
    await page.goto(url + path);
    await page.locator("main section").first().waitFor();
    await page.locator(".set-hint.loading").waitFor({ state: "hidden" });
    if (/clients|machines/.test(path)) await clients.waitFor();
    await capture(page, prefix + path.slice("/settings".length).replaceAll("/", "-"));
  }
}

const admin = {
  users: /mai@mutex.solutions/,
  invites: /jo@acme.dev/,
  signin: /CADENZA_SIGNUP/,
  // The seeded report is about the page of the admin who looks, so it does not say who sent it.
  reports: /another admin decides it/,
  log: /Invited someone/,
  server: /^Version$/,
};

for (const width of [1280, 412]) {
  for (const colorScheme of ["light", "dark"] as const) {
    test.describe(`${width} ${colorScheme}`, () => {
      test.use({ viewport: { width, height: width === 412 ? 915 : 800 }, colorScheme, hasTouch: width === 412, isMobile: width === 412 });

      test("seeded screens", async ({ page, world }) => {
        test.setTimeout(240_000);
        const { url, token, ids } = world;
        await page.goto(url);
        await page.getByRole("button", { name: /email me/i }).waitFor();
        await expect(page.locator("html")).toHaveAttribute("data-mode", colorScheme);
        await capture(page, "sign-in");
        await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
        await page.goto(url);
        await page
          .getByRole("link", { name: /Checkout redesign/ })
          .first()
          .waitFor();
        await page
          .getByText(/Alex Le sent you/)
          .first()
          .waitFor();
        await capture(page, "library");

        await page.goto(`${url}/a/${ids.a1}`);
        await expect(page.getByRole("tab")).toHaveCount(2);
        await page
          .getByText(/Keep the promo field/)
          .first()
          .waitFor();
        await page.getByRole("region", { name: /wants to publish/ }).waitFor();
        await captureVersion(page, "artifact-question");
        await page.getByRole("tab").first().click();
        await expect(page.getByRole("tab").first()).toHaveAttribute("aria-selected", "true");
        await page
          .getByText(/The label still says/)
          .first()
          .waitFor();
        await captureVersion(page, "artifact-version-1");

        await page.goto(`${url}/a/${ids.c1}`);
        await page
          .getByText(/Cap uploads at 10 s/)
          .first()
          .waitFor();
        await capture(page, "artifact-decision");

        await page.goto(`${url}/a/${ids.a8}`);
        await page.getByRole("main").getByRole("button", { name: "More", exact: true }).click();
        await page.getByRole("menuitem", { name: /^Share/ }).click();
        await page.getByRole("combobox", { name: "Email or @name" }).waitFor();
        await capture(page, "share");
        await page.getByRole("radio", { name: "Publish" }).click();
        await page.getByText(/^Version \d+ is public$/).waitFor();
        await capture(page, "share-publish");
        await page.getByRole("button", { name: /^Public pages/ }).click();
        await page.locator(".share-page .cell").first().click();
        await page.getByRole("textbox", { name: "Address" }).waitFor();
        await capture(page, "share-page");

        await settings(page, url, false);
        for (const [section, ready] of Object.entries(admin)) {
          await page.goto(`${url}/admin/${section}`);
          await page.getByText(ready).first().waitFor();
          await capture(page, `admin-${section}`);
        }
        await page.goto(`${url}/admin/signin`);
        await page.getByRole("button", { name: /Company SSO/ }).click();
        await page.getByRole("dialog", { name: "Company SSO" }).getByRole("button", { name: "Save" }).waitFor();
        await capture(page, "admin-signin-sso");
      });

      test("empty states", async ({ page, empty }) => {
        const { url, token } = empty;
        await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
        await page.goto(url);
        await page.getByText("Nothing here yet.").first().waitFor();
        await expect(page.locator('a[href^="/a/"]')).toHaveCount(0);
        await capture(page, "empty-library");
        await settings(page, url, true);
      });
    });
  }
}
