// The Filter menu with many agents: how far it goes down, what says that there is more below, and that nothing is cut.
import { fakeLibrary, libItem } from "@cadenza/app-state/test/library";
import type { LibraryQuery } from "@cadenza/app-transport/api";
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test, type World } from "./world.ts";

test.use({ serviceWorkers: "block" });

const AGENTS = [
  "claude-code",
  "codex",
  "gemini",
  "opencode",
  "cursor",
  "dsh",
  "hermes",
  "a-very-long-name-of-an-agent-nobody-has-heard-of",
];

async function open(page: Page, world: World, width: number, fontSize = 0) {
  const library = fakeLibrary(AGENTS.map((agent, n) => libItem(`a${n}`, { agent, updated_at: Date.now() - n * 60_000 })));
  await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  await page.route(/\/api\/v1\/library(\?|$)/, async (route) => {
    const q = Object.fromEntries(new URL(route.request().url()).searchParams);
    await route.fulfill({ json: await library.client.call("library", { query: { ...q, limit: 50 } as LibraryQuery }) });
  });
  await page.setViewportSize({ width, height: 700 });
  await page.goto(world.url);
  if (fontSize) await page.addStyleTag({ content: `html { font-size: ${fontSize}px !important; }` });
  await page.getByRole("button", { name: /^Filter/ }).click();
  await expect(page.getByRole("menuitemradio", { name: "Codex, agent" })).toBeVisible();
  return library;
}

/** Runs in the page: the menu, its chevron, and how a row by keyboard stands to it. */
function measure() {
  const menu = document.querySelector<HTMLElement>(".menu")!;
  const more = menu.querySelector(".mi-more")!;
  const box = (e: Element) => e.getBoundingClientRect();
  return {
    under: Math.round(innerHeight - box(menu).bottom),
    scrolls: menu.scrollHeight > menu.clientHeight,
    shown: getComputedStyle(more).visibility === "visible",
    icon: box(more.querySelector("svg")!).width,
    gap: Math.round(box(menu).bottom - box(more).bottom),
    wide: [...menu.querySelectorAll(".mi")].filter((r) => r.scrollWidth > r.clientWidth || box(r).right > innerWidth).length,
  };
}

const SCREENS = [
  { name: "a wide window", width: 1280, under: 16 },
  { name: "a narrow one", width: 390, under: 0 },
  { name: "text at 200%", width: 1280, fontSize: 30, under: 16 },
] as const;

for (const s of SCREENS)
  test(`the Filter menu in ${s.name} ends at the edge, and a chevron stands there while there is more`, async ({ page, world }) => {
    await open(page, world, s.width, "fontSize" in s ? s.fontSize : 0);
    const { icon, ...rest } = await page.evaluate(measure);
    expect(rest).toEqual({ under: s.under, scrolls: true, shown: true, gap: 0, wide: 0 });
    expect(icon).toBeGreaterThanOrEqual(16);
    // By keyboard every row stops above the chevron.
    const rows = await page.locator(".menu .mi").count();
    for (let n = 1; n < rows; n++) {
      await page.keyboard.press("ArrowDown");
      const covered = await page.evaluate(async () => {
        // As painted: a menu says that it scrolled with the next frame.
        await new Promise(requestAnimationFrame);
        const more = document.querySelector(".mi-more")!;
        const under = document.activeElement!.getBoundingClientRect().bottom > more.getBoundingClientRect().top + 1;
        return getComputedStyle(more).visibility === "visible" && under;
      });
      expect(covered, `row ${n}`).toBe(false);
    }
    await page.locator(".menu").evaluate((m) => m.scrollTo(0, m.scrollHeight));
    await expect.poll(async () => (await page.evaluate(measure)).shown).toBe(false);
  });

test("a name stands further in than From agents, with the mark of its rows; one without a color of its own is gray", async ({
  page,
  world,
}) => {
  await open(page, world, 1280);
  const seen = await page.evaluate(() => {
    const words = document.createRange();
    words.selectNodeContents([...document.querySelectorAll(".mi-tx")].find((t) => t.textContent === "From agents")!);
    const mark = (at: string, agent: string) => document.querySelector(`${at} .mark[data-agent="${agent}"]`)!;
    const color = (at: string, agent: string) => getComputedStyle(mark(at, agent)).backgroundColor;
    return {
      further: mark(".menu", "codex").getBoundingClientRect().left - words.getBoundingClientRect().left,
      rem: parseFloat(getComputedStyle(document.documentElement).fontSize),
      same: ["codex", "gemini", "cursor"].every((a) => color(".menu", a) === color(".lib-list", a)),
      gray: new Set(["opencode", "cursor", "dsh", "hermes"].map((a) => color(".menu", a))).size,
      colors: new Set(["claude-code", "codex", "gemini", "cursor"].map((a) => color(".menu", a))).size,
    };
  });
  expect(seen).toEqual({ further: seen.rem, rem: seen.rem, same: true, gray: 1, colors: 4 });
});

test("a tap on a name shows that agent's work alone, on an older server nothing of the filter is there", async ({ page, world }) => {
  const library = await open(page, world, 1280);
  await page.getByRole("menuitemradio", { name: "Codex, agent" }).click();
  await expect(page.locator(".lib-list .lrow")).toHaveCount(1);
  await expect(page.getByRole("status").filter({ hasText: /of/ })).toHaveText(/^1 of 8 · Codex×Clear$/);
  library.older = true;
  await page.reload();
  await page.getByRole("button", { name: /^Filter/ }).click();
  await expect(page.getByRole("menuitemcheckbox", { name: /^Agents can read/ })).toBeVisible();
  await expect(page.getByRole("menuitemcheckbox", { name: /^Only you/ })).toHaveCount(0);
  await expect(page.getByRole("menuitemradio", { name: /, agent$/ })).toHaveCount(0);
});
