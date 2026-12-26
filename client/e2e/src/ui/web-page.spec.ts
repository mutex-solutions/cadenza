// An agent's web page drawn in the page, in a real browser and without a server: the built viewer on a page with the
// web app's themes ("web") and on one with a copy page's policy ("public"). The pages are files in pages/, like those
// agents post. A page is shown as its author made it; the reader's theme is only offered to it as variables.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Frame, test } from "@playwright/test";
import { e2eDir } from "../paths.ts";
import { Host, LIGHT, DARK, OTHER_LIGHT, OTHER_DARK, screenPart, styles } from "./web-page-host.ts";

// A page as agents write them: white and grays, a few colors that mean something, system fonts.
const STYLED = `<!doctype html><html><head><style>
:root{--edge:#e5e7eb;--soft:#6b7280}
body{margin:0;padding:24px;background:#f7f7f8;color:#222;font-family:system-ui,-apple-system,"Segoe UI",sans-serif}
.card{background:#fff;border:1px solid var(--edge);border-radius:8px;padding:16px;box-shadow:0 1px 3px rgba(0,0,0,.2)}
.muted{color:var(--soft)}
.head{background:linear-gradient(#ffffff,#eeeeee);padding:8px}
.warn{color:#92400e}
code{font-family:Menlo,Consolas,monospace}
</style></head><body>
<div class="card"><p id="text">Text</p><p class="muted">Muted</p><p id="inline" style="color:#666;background:#fafafa">Inline</p>
<div class="head">Head</div><p class="warn">Warn</p><code>code</code>
<svg width="120" height="40"><rect id="rail" y="24" width="120" height="6" fill="#e5e7eb"/><text id="label" x="0" y="38" fill="#333">label</text></svg>
</div></body></html>`;
/** What that page draws with, as its author wrote it. */
const STYLED_OWN = {
  "body background-color": "rgb(247, 247, 248)",
  ".card background-color": "rgb(255, 255, 255)",
  ".card border-top-color": "rgb(229, 231, 235)",
  "#text color": "rgb(34, 34, 34)",
  ".muted color": "rgb(107, 114, 128)",
  "#inline color": "rgb(102, 102, 102)",
  "#inline background-color": "rgb(250, 250, 250)",
  ".head background-image": "linear-gradient(rgb(255, 255, 255), rgb(238, 238, 238))",
  ".warn color": "rgb(146, 64, 14)",
  "code font-family": "Menlo, Consolas, monospace",
  "body font-family": 'system-ui, -apple-system, "Segoe UI", sans-serif',
  "#rail fill": "rgb(229, 231, 235)",
  "#label fill": "rgb(51, 51, 51)",
};
const styled = async (frame: Frame) => {
  const asked = Object.keys(STYLED_OWN).map((key) => key.replace(" ", "|"));
  const got = await styles(frame, asked);
  return Object.fromEntries(asked.map((key, at) => [key.replace("|", " "), got[at]!]));
};

// Pages with a design meant as one: what makes each so, and its own background.
const DESIGNS: Record<string, [html: string, paper: string]> = {
  navy: ["<!doctype html><style>body{background:#0b1020;color:#e6e9f2}</style><h1>Night</h1><p>Words</p>", "rgb(11, 16, 32)"],
  brand: ["<!doctype html><style>body{background:#2563eb;color:#fff}</style><h1>Brand</h1><p>Words</p>", "rgb(37, 99, 235)"],
  screen: [
    "<!doctype html><style>body{margin:0}.app{height:100vh;background:#fff;color:#111}</style><div class=app><h1>App</h1><p>Words</p></div>",
    "rgba(0, 0, 0, 0)",
  ],
  photo: [
    `<!doctype html><style>body{background:#eee url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='8' height='8'%3E%3Crect width='4' height='4' fill='%23ccc'/%3E%3C/svg%3E");color:#111}</style><h1>Paper</h1><p>Words</p>`,
    "rgb(238, 238, 238)",
  ],
  both: [
    "<!doctype html><style>body{background:#fff;color:#111}@media (prefers-color-scheme:dark){body{background:#111;color:#eee}}</style><h1>Both</h1><p>Words</p>",
    "rgb(255, 255, 255)",
  ],
};

for (const kind of ["web", "public"] as const) {
  test.describe(kind, () => {
    test("a plain report is as tall as what it shows, black on the artifact's background or on white in dark, with no bar", async ({
      page,
    }) => {
      const host = new Host(page, kind);
      for (const theme of [DARK, LIGHT]) {
        await page.unrouteAll();
        await host.open(["report"], theme);
        const [inside, box] = [await host.inside(), await host.box()];
        expect(inside.fits).toBe(true);
        expect(Math.abs(box.height - inside.need)).toBeLessThanOrEqual(1);
        // Nothing of ours colors the page: its text is the browser's black. On a light screen the artifact's
        // background shows through; on a dark one the browser's white stands behind it.
        expect([inside.color, inside.bg, inside.bodyBg]).toEqual(["rgb(0, 0, 0)", "rgba(0, 0, 0, 0)", "rgba(0, 0, 0, 0)"]);
        const [paper, around] = [
          await host.painted(box.x + box.width - 3, box.y + 3),
          await host.painted(box.x + box.width - 3, box.y - 3),
        ];
        if (theme === DARK) expect(paper).toEqual([255, 255, 255]);
        else expect([paper, paper.join() === "255,255,255"]).toEqual([around, false]);
        // No box, no bar: the frame is as wide as the text around it and nothing is offered under it.
        const above = (await page.locator("#above").boundingBox())!;
        expect(box.x).toBeCloseTo(above.x, 0);
        expect(box.width).toBeCloseTo(above.width, 0);
        await expect(page.locator(".cz-page-line")).toBeHidden();
        expect(await page.locator(".cz-page-line button").count()).toBe(1);
        expect(await page.locator(".cz-webpage").evaluate((el) => getComputedStyle(el).borderTopWidth)).toBe("0px");
        // The text below follows right after it.
        const below = (await page.locator("#below").boundingBox())!;
        expect(below.y - (box.y + box.height)).toBeLessThan(40);
      }
    });

    test("a page that uses the variables matches the reader's theme, and follows a change of theme without loading again", async ({
      page,
    }) => {
      const host = new Host(page, kind);
      await host.open(["variables"], OTHER_DARK);
      await expect(page.locator(".cz-page-line")).toBeHidden();
      const card = () => host.agent().evaluate(() => getComputedStyle(document.querySelector(".card")!).backgroundColor);
      const surface = () =>
        page.evaluate(() => {
          const probe = document.createElement("span");
          probe.style.color = "var(--_surface)";
          document.querySelector(".cz-page")!.append(probe);
          const color = getComputedStyle(probe).color;
          probe.remove();
          return color;
        });
      const first = await card();
      expect(first).toBe(await surface());
      expect((await host.inside()).offered).not.toBe("");
      // What the reader did in the page stays: it is not loaded again.
      await host.agent().evaluate(() => (document.title = "kept"));
      await host.setTheme(LIGHT);
      await expect.poll(card).not.toBe(first);
      expect(await card()).toBe(await surface());
      expect(await host.agent().evaluate(() => document.title)).toBe("kept");
      await host.setTheme(DARK);
      await expect.poll(async () => (await card()) === (await surface())).toBe(true);
    });

    test("a page with its own colors is shown as its author made it, in every theme, and nothing in it is changed", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["styled.html"] = STYLED;
      await host.open(["styled"], DARK);
      const body = () => host.agent().evaluate(() => document.body.outerHTML);
      const made = await body();
      for (const theme of [DARK, OTHER_LIGHT, OTHER_DARK, LIGHT]) {
        const offered = (await host.inside()).offered;
        await host.setTheme(theme);
        if (theme !== DARK && kind === "web") await expect.poll(async () => (await host.inside()).offered).not.toBe(offered);
        expect(await styled(host.agent())).toEqual(STYLED_OWN);
      }
      expect(await body()).toBe(made);
      // Its head holds what it brought, and before that our policy, the variables and our script: no rule of ours for it.
      expect(await host.agent().evaluate(() => [...document.head.children].map((el) => el.tagName))).toEqual([
        "META",
        "STYLE",
        "SCRIPT",
        "STYLE",
      ]);
      const ours = await host.agent().evaluate(() => document.head.children[1]!.textContent!);
      expect(ours.replace(/@font-face\s*\{[^}]*\}/g, "").trim()).toMatch(
        /^:where\(:root\)\{[^{}]*\}html\[data-cz-fit\]\{overflow-y:hidden!important\}$/,
      );
      await expect(page.locator(".cz-page-line")).toBeHidden();
    });

    test("a page with a design meant as one keeps it on a dark and on a light screen", async ({ page }) => {
      const host = new Host(page, kind);
      for (const [name, [html]] of Object.entries(DESIGNS)) host.extra[`${name}.html`] = html;
      const names = Object.keys(DESIGNS);
      for (const theme of [DARK, LIGHT]) {
        await page.unrouteAll();
        await host.open(names, theme);
        for (const [n, name] of names.entries()) {
          // Rules of its own for light and dark follow the device, as in a browser: dark on a copy's page here, light
          // in the app, whose theme is not the device's.
          const paper = name === "both" && theme === DARK && kind === "public" ? "rgb(17, 17, 17)" : DESIGNS[name]![1];
          expect((await host.inside(n)).bodyBg, name).toBe(paper);
        }
      }
    });

    test("content that opens later makes the page taller, and closing it makes it shorter", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["opens-later"], LIGHT);
      const closed = (await host.box()).height;
      await host.agent().locator("summary").click();
      await expect.poll(async () => (await host.box()).height).toBeGreaterThan(closed + 300);
      expect((await host.inside()).fits).toBe(true);
      await host.agent().locator("summary").click();
      await expect.poll(async () => Math.abs((await host.box()).height - closed)).toBeLessThanOrEqual(1);
    });

    test("a mock as tall as its window keeps the height of the screen part, scrolls inside and offers Full screen", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["mock-100vh"], LIGHT);
      expect(Math.round((await host.box()).height)).toBe(screenPart());
      await expect(page.getByRole("button", { name: "Full screen", exact: true })).toBeVisible();
      expect(
        await host.agent().evaluate(() => document.querySelector("main")!.scrollHeight > document.querySelector("main")!.clientHeight),
      ).toBe(true);
    });

    test("the words of Full screen grow with the reader's text size", async ({ page }) => {
      await new Host(page, kind).open(["mock-100vh"], LIGHT);
      const size = () =>
        page.getByRole("button", { name: "Full screen", exact: true }).evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
      const before = await size();
      await page.evaluate(() => (document.documentElement.style.fontSize = "32px"));
      expect(await size()).toBe(2 * before);
    });

    for (const name of ["taller-than-frame", "half-height"])
      test(`a page sized by its frame (${name}) neither grows nor shrinks for ever`, async ({ page }) => {
        const host = new Host(page, kind);
        host.extra["taller-than-frame.html"] =
          '<!doctype html><body style="margin:0"><div style="height:102vh">a little taller than its frame</div>';
        const heights: number[] = [];
        await page.exposeFunction("sawHeight", (h: number) => heights.push(h));
        await page.addInitScript(() => {
          new MutationObserver(() => {
            const wrap = document.querySelector<HTMLElement>(".cz-page");
            if (wrap)
              (window as unknown as { sawHeight: (h: number) => void }).sawHeight(
                parseFloat(wrap.style.getPropertyValue("--cz-page-h")) || 0,
              );
          }).observe(document, { subtree: true, attributes: true, attributeFilter: ["style"] });
        });
        await host.open([name], LIGHT);
        expect(Math.round((await host.box()).height)).toBe(screenPart());
        // It was followed a few times, then left at the height of the screen part.
        expect(heights.filter((h) => h > 0).length).toBeLessThanOrEqual(3);
        await expect(page.getByRole("button", { name: "Full screen", exact: true })).toBeVisible();
        // Inside, the rest can be reached by scrolling.
        expect(await host.agent().evaluate(() => getComputedStyle(document.documentElement).overflowY)).not.toBe("hidden");
      });

    test("a wide table scrolls sideways inside the page, which offers Full screen", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["wide-table"], LIGHT, 390);
      const inside = await host.inside();
      expect(inside.wide).toBe(true);
      expect(inside.fits).toBe(true);
      const box = await host.box();
      expect(box.width).toBeLessThanOrEqual(390);
      // The app's page itself does not scroll sideways.
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      const full = page.getByRole("button", { name: "Full screen", exact: true });
      await full.click();
      await expect.poll(async () => (await host.box()).width).toBe(390);
      expect((await host.box()).height).toBeGreaterThan(800);
      await page.keyboard.press("Escape");
      await expect.poll(async () => Math.abs((await host.box()).height - box.height)).toBeLessThanOrEqual(1);
    });

    test("leaving full screen returns to the same place", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["big.html"] = '<!doctype html><div style="width:1200px;height:3000px">big</div>';
      await host.open(["big"], LIGHT, 390);
      const full = page.locator(".cz-fullscreen-btn");
      await full.scrollIntoViewIfNeeded();
      const at = await page.evaluate(() => window.scrollY);
      expect(at).toBeGreaterThan(500);
      await full.click();
      await expect(full).toHaveText("Exit full screen");
      await full.click();
      await expect(full).toHaveText("Full screen");
      expect(await page.evaluate(() => window.scrollY)).toBe(at);
    });

    test("side by side, the strip is as tall as the page on screen, and Next moves only sideways", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["long.html"] = '<!doctype html><div style="height:6000px">long</div>';
      host.extra["short.html"] = '<!doctype html><div style="height:1500px">short</div>';
      await host.open(["long", "short"], LIGHT, 390, false);
      const tall = () => page.evaluate(() => Math.round(document.querySelector(".cz-track")!.getBoundingClientRect().height));
      await expect.poll(tall).toBeGreaterThan(6000);
      const next = page.getByRole("button", { name: "Next attachment" });
      const back = page.getByRole("button", { name: "Previous attachment" });
      await next.click();
      await expect(page.locator(".cz-counter")).toHaveText("2 / 2");
      await expect.poll(tall).toBeLessThan(1700);
      await expect.poll(tall).toBeGreaterThan(1500);
      await back.click();
      await expect.poll(() => page.evaluate(() => document.querySelector(".cz-track")!.scrollLeft)).toBe(0);
      await expect.poll(tall).toBeGreaterThan(6000);
      // With both pages drawn: the page stays where it is, only the strip moves.
      await page.evaluate(() => window.scrollTo(0, 60));
      await next.click();
      await expect.poll(tall).toBeLessThan(1700);
      expect(await page.evaluate(() => window.scrollY)).toBe(60);
      await expect(back).toBeInViewport();
    });

    test("a page taller than the limit stops there and scrolls inside for the rest", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["tall.html"] = '<!doctype html><div style="height:80000px">tall</div><p id="end">end</p>';
      await host.open(["tall"], LIGHT);
      expect(Math.round((await host.box()).height)).toBe(50_000);
      await host.agent().evaluate(() => document.getElementById("end")!.scrollIntoView());
      expect(await host.agent().evaluate(() => window.scrollY)).toBeGreaterThan(20_000);
    });

    test("a link in the page still opens through the app, and the page learns nothing of the app", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["spy.html"] = `<!doctype html><a href="https://example.org/x">out</a><script>
        window.heard = [];
        addEventListener("message", (e) => heard.push(e.data));
        try { parent.document.title; window.reached = true } catch { window.reached = false }
      </script>`;
      await host.open(["spy"], DARK);
      await host.agent().locator("a").click();
      await expect.poll(() => page.evaluate(() => (window as unknown as { opened?: string }).opened)).toBe("https://example.org/x");
      if (kind === "web") {
        // Its own script runs, and hears none of what the app tells ours.
        const offered = (await host.inside()).offered;
        await host.setTheme(LIGHT);
        await expect.poll(async () => (await host.inside()).offered).not.toBe(offered);
        expect(
          await host
            .agent()
            .evaluate(() => [
              (window as unknown as { heard: unknown[] }).heard.length,
              (window as unknown as { reached: boolean }).reached,
            ]),
        ).toEqual([0, false]);
      } else expect(await host.agent().evaluate(() => "heard" in window)).toBe(false);
    });
  });
}

test("where a copy's page keeps scripts off, a script-drawn chart stays empty and the rest is in the page", async ({ page }) => {
  const host = new Host(page, "public");
  await host.open(["dashboard"], LIGHT);
  expect((await host.inside()).fits).toBe(true);
  expect(
    await host
      .agent()
      .evaluate(() => (document.getElementById("bars") as HTMLCanvasElement).getContext("2d")!.getImageData(40, 250, 1, 1).data[3]),
  ).toBe(0);
});

test("the reader's own font files go into the page as data, and only those already loaded", async ({ page }) => {
  const host = new Host(page, "web");
  const font = readFileSync(join(e2eDir, "../apps/web/node_modules/@fontsource-variable/geist/files/geist-latin-wght-normal.woff2"));
  host.font = font;
  await page.addInitScript(() => {
    addEventListener("DOMContentLoaded", () => {
      const style = document.createElement("style");
      // The second face is for letters this page never shows: its file is not loaded, and not handed on.
      style.textContent = `:root{--prose:"Geist Variable",system-ui,sans-serif}
@font-face{font-family:"Geist Variable";src:url(/fonts/a.woff2) format("woff2");font-weight:100 900;unicode-range:U+0-FF}
@font-face{font-family:"Geist Variable";src:url(/fonts/b.woff2) format("woff2");font-weight:100 900;unicode-range:U+400-4FF}`;
      document.head.append(style);
      // The reader's screen shows text in that font, so its file is loaded.
      document.getElementById("above")!.style.fontFamily = '"Geist Variable"';
    });
  });
  // Only a page that asks for the reader's font draws with it.
  host.extra["mine.html"] = '<!doctype html><body style="font-family:var(--cz-font,serif)"><p id="mine">Words</p>';
  host.extra["own.html"] = '<!doctype html><body style="font-family:Georgia,serif"><p>Words</p>';
  await host.open(["mine", "own"], LIGHT);
  await expect
    .poll(() =>
      host
        .agent()
        .evaluate(() => [...document.fonts].filter((f) => f.family.includes("Geist Variable")).map((f) => `${f.unicodeRange} ${f.status}`)),
    )
    .toEqual(["U+0-FF loaded"]);
  // The page drew its text with it, and asked the network for nothing.
  expect(await host.agent().evaluate(() => document.fonts.check('16px "Geist Variable"'))).toBe(true);
  expect((await styles(host.agent(), ["#mine|font-family"]))[0]).toContain("Geist Variable");
  expect((await styles(host.agent(1), ["p|font-family"]))[0]).toBe("Georgia, serif");
});
