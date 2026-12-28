// The comment button of every part of an artifact, with the real server, sizes and stylesheets: on the web, and in the
// page the phone app shows in its WebView.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { createClient } from "@cadenza/app-transport";
import { expect, type Page } from "@playwright/test";
import { jsCall } from "../../../apps/mobile/src/lib/bridge.ts";
import { buildHostHtml } from "../../../apps/mobile/src/lib/hostHtml.ts";
import { sessionCookie } from "../owner.ts";
import { e2eDir } from "../paths.ts";
import { axeProblems } from "./axe.ts";
import { layoutProblems } from "./layout.ts";
import { test, type World } from "./world.ts";

// Together they have every kind of block the world has, a text with headings, one without, and plain files.
const ARTIFACTS = ["a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "f1", "d1", "p1", "r1"];
const KEY = "test-key";
const viewerDist = join(e2eDir, "../packages/viewer/dist");

/** Runs in the page: what is wrong with the place of its comment buttons. */
function buttonProblems(): string[] {
  const problems: string[] = [];
  const width = document.documentElement.clientWidth;
  const all = [...document.querySelectorAll<HTMLElement>(".cz-comment")].filter((b) => b.checkVisibility({ visibilityProperty: true }));
  if (!all.length) problems.push("no button at all");
  // A track with one part has nowhere to go sideways, also not by a button's touch area.
  for (const track of document.querySelectorAll(".cz-track"))
    if (track.children.length === 1 && track.scrollWidth > track.clientWidth) problems.push("the track can be moved sideways");
  for (const b of all) {
    const name = b.getAttribute("aria-label") ?? "";
    b.scrollIntoView({ block: "center", behavior: "instant" });
    const at = b.getBoundingClientRect();
    if (at.left < 0 || at.right > width) problems.push(`${name}: outside the window`);
    const [x, y] = [at.left + at.width / 2, at.top + at.height / 2];
    // It is pressed where a finger lands beside it, too: 44 px each way.
    const hit = (dx: number, dy: number) => document.elementFromPoint(x + dx, y + dy)?.closest(".cz-comment") === b;
    const reach = Array.from({ length: 121 }, (_, i) => i - 60);
    const wide = reach.filter((d) => hit(d, 0)).length;
    const high = reach.filter((d) => hit(0, d)).length;
    if (wide < 43 || high < 43) problems.push(`${name}: a touch area of ${wide} x ${high}`);
    // Nothing cuts its edges off; a track that moved sideways may stop half a pixel beside its part.
    for (let el = b.parentElement; el; el = el.parentElement) {
      const box = el.getBoundingClientRect();
      if (getComputedStyle(el).overflowY !== "visible" && (box.top > at.top || box.right <= at.right - 1))
        problems.push(`${name}: cut off`);
    }
    // On a file's line it comes after Download, not on a row of its own.
    const icon = b.parentElement?.querySelector(":scope > .cz-file-icon")?.getBoundingClientRect();
    if (icon && Math.abs(icon.top + icon.height / 2 - y) > 3) problems.push(`${name}: not on the file's row`);
    const title = b.closest<HTMLElement>(".cz-commentable") ?? b.parentElement?.querySelector<HTMLElement>(":scope > h3");
    if (!title) continue;
    const range = document.createRange();
    range.selectNodeContents(title);
    if (b.parentElement === title) range.setEndBefore(b);
    const lines = [...range.getClientRects()].filter((r) => r.width > 1);
    const first = lines[0];
    if (first && Math.abs(first.top + first.height / 2 - y) > 3)
      problems.push(`${name}: ${Math.round(y - first.top - first.height / 2)} px off the middle of its title`);
    if (lines.some((r) => r.right > at.left && r.bottom > at.top + 1 && r.top < at.bottom - 1)) problems.push(`${name}: on its title`);
  }
  window.scrollTo({ top: 0, behavior: "instant" });
  return problems;
}

/** Runs in the page: whether the attachment on screen is whole, down to the touch area of a button at its end. */
function cutBelow(): string[] {
  return [...document.querySelectorAll<HTMLElement>(".cz-track")].flatMap((track) => {
    const box = track.getBoundingClientRect();
    const shown = [...track.children].map((el) => el.getBoundingClientRect()).find((r) => Math.abs(r.left - box.left) < 2);
    const low = shown && getComputedStyle(track).overflowY !== "visible" ? shown.bottom + 8 - box.bottom : 0;
    return low > 0.5 ? [`${Math.round(low)} px cut off below`] : [];
  });
}

/** Where every part begins and ends, once pictures and charts are there. */
async function settled(page: Page): Promise<number[]> {
  let last = "";
  await expect
    .poll(
      async () => {
        const before = last;
        last = JSON.stringify(await page.evaluate(places));
        return last === before;
      },
      { intervals: [500], timeout: 20_000 },
    )
    .toBe(true);
  return JSON.parse(last) as number[];
}

/** Runs in the page: where every part begins and ends. */
function places(): number[] {
  return [...document.querySelectorAll(".cz-slot, .cz-att, .cz-slot > h3, .cz-page-title")].flatMap((el) => {
    const { top, bottom } = el.getBoundingClientRect();
    return [Math.round((top + window.scrollY) * 2) / 2, Math.round((bottom + window.scrollY) * 2) / 2];
  });
}

async function look(page: Page, name: string, fullPage = true) {
  await page.screenshot({ path: join(test.info().project.outputDir, `${name}.png`), fullPage, animations: "disabled", timeout: 30_000 });
}

async function open(page: Page, { url, token, ids }: World, key: string) {
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.goto(`${url}/a/${ids[key]}`);
  await page.locator(".cz-comment").first().waitFor();
  await page.evaluate(() => document.fonts.ready);
}

// The world is filled within a test's time, and one test opens every artifact.
test.describe.configure({ timeout: 240_000 });

for (const width of [1280, 390])
  for (const colorScheme of ["light", "dark"] as const)
    test.describe(`${width} ${colorScheme}`, () => {
      test.use({ viewport: { width, height: 844 }, colorScheme });
      const name = `${width}-${colorScheme}`;

      test("web: every part has its button on its title line, and nothing moves for it", async ({ page, world }) => {
        for (const key of ARTIFACTS) {
          await open(page, world, key);
          expect.soft(await page.evaluate(buttonProblems), key).toEqual([]);
          expect.soft(await page.evaluate(layoutProblems), key).toEqual([]);
          if (width === 1280 || key === "a1") expect.soft(await axeProblems(page), key).toEqual([]);
          await look(page, `${name}-comments-${key}`);
          await expect.soft.poll(() => page.evaluate(cutBelow), key).toEqual([]);
          const next = page.locator(".cz-nav button").last();
          while ((await next.isVisible()) && (await next.isEnabled())) {
            await next.click();
            await expect.soft.poll(() => page.evaluate(cutBelow), key).toEqual([]);
          }
          // A plain picture and a text without headings have a line of their own for it.
          const before = await settled(page);
          const gone = await page.addStyleTag({ content: ".cz-comment{display:none!important}" });
          if (!(await page.locator(".cz-comment-line").count())) expect.soft(await page.evaluate(places), key).toEqual(before);
          await gone.evaluate((el) => (el as Element).remove());
        }
      });

      test("web: a comment on a block is written, counted, and moves nothing", async ({ page, world }) => {
        // Every view comments on a block of its own artifact.
        const key = { "1280-light": "a4", "1280-dark": "a5", "390-light": "a7", "390-dark": "a9" }[name]!;
        await open(page, world, key);
        const button = page.locator(".cz-slot > .cz-comment").first();
        const label = (await button.getAttribute("aria-label"))!;
        const before = await settled(page);
        await button.focus();
        await page.keyboard.press("Enter");
        const dialog = page.getByRole("dialog");
        await dialog.getByRole("textbox").fill("Say which day this is.");
        await look(page, `${name}-comment-dialog`, false);
        expect.soft(await page.evaluate(layoutProblems)).toEqual([]);
        expect.soft(await axeProblems(page)).toEqual([]);
        await dialog.getByRole("button", { name: "Send" }).click();
        await expect(dialog).toHaveCount(0);
        await expect(button).toHaveText("1");
        expect(await button.getAttribute("aria-label")).not.toBe(label);
        await expect(button).toBeFocused();
        expect(await page.evaluate(places)).toEqual(before);
        await look(page, `${name}-comment-counted`, false);
        await button.click();
        await expect(dialog.getByText("Say which day this is.")).toBeVisible();
        await look(page, `${name}-comment-read`, false);
      });

      test("phone: every part has its button in the page the app shows", async ({ page, world }) => {
        const client = createClient({ baseUrl: world.url, token: () => world.token });
        const views = await Promise.all(ARTIFACTS.map((key) => client.call("thread-view", { params: { id: world.ids[key]! } })));
        const said: string[] = [];
        await page.exposeFunction("toApp", (raw: string) => said.push(raw));
        await page.addInitScript(() => {
          const { toApp } = window as unknown as { toApp: (raw: string) => void };
          Object.assign(window, { ReactNativeWebView: { postMessage: toApp } });
        });
        await page.route("https://cadenza.test/**", (route) =>
          new URL(route.request().url()).pathname === "/viewer/viewer.js"
            ? route.fulfill({ contentType: "text/javascript", body: readFileSync(join(viewerDist, "viewer.js"), "utf8") })
            : route.fulfill({
                contentType: "text/html",
                body: buildHostHtml({ serverUrl: "https://cadenza.test", theme: colorScheme, key: KEY, nonce: "n1" }),
              }),
        );
        await page.goto("https://cadenza.test/");
        await expect.poll(() => said.some((m) => m.includes('"ready"'))).toBe(true);
        // A text that begins with a heading: two buttons, one under the other.
        const value = { md: "", html: "<h2>Plan</h2><p>Monday</p>" };
        const data = { template: "t", slots: [{ name: "text", block: "text", label: "Text", value }] };
        const text = { id: "text", title: "Text", attachments: [{ index: 0, template: "t", data }], summary_html: "" };
        for (const [i, post] of [...views.map((view) => view.posts.at(-1)!), text].entries()) {
          await page.evaluate(jsCall("comments", { postId: post.id, write: true, hint: i === 0, counts: {} }));
          await page.evaluate(
            jsCall("render", [{ id: post.id, title: post.title, attachments: post.attachments, summary_html: post.summary_html }]),
          );
          await page.locator(".cz-comment").first().waitFor();
          expect.soft(await page.evaluate(buttonProblems), ARTIFACTS[i] ?? "text").toEqual([]);
          await look(page, `${name}-phone-${ARTIFACTS[i] ?? "text"}`);
          await page.locator(".cz-comment").first().click();
          await expect.poll(() => said.some((m) => m.includes('"comment"') && m.includes(post.id))).toBe(true);
        }
      });
    });

test("with text twice as large every button is whole, beside its title", async ({ page, world }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  for (const key of ["a1", "a5", "a8"]) {
    await open(page, world, key);
    await page.addStyleTag({ content: "html{font-size:200%!important}.cz-body{font-size:200%!important}" });
    expect.soft(await page.evaluate(buttonProblems), key).toEqual([]);
    await look(page, `390-large-text-${key}`);
  }
});

test("a public page has no comment button", async ({ page, world }) => {
  const client = createClient({ baseUrl: world.url, token: () => world.token });
  const { copies } = await client.call("artifact-copies", { params: { id: world.ids.a8! } });
  await page.goto(copies[0]!.link!);
  await page.locator("h1, h2, h3").first().waitFor();
  await expect(page.locator(".cz-comment")).toHaveCount(0);
});
