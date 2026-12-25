// Every sample page in pages/, in every theme: nothing unreadable and nothing left as a light block; and, when
// CADENZA_SHOTS names a folder, pictures of each in My theme and Original.
import { mkdirSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { Host, type Theme, LIGHT, DARK, OTHER_LIGHT, OTHER_DARK, audit, SHOTS as SHOTS_DIR } from "./web-page-host.ts";

// The eleven sample pages, ten as agents write them, and three a review asked for.
const SHOTS = SHOTS_DIR;
const SAMPLES = [
  "report",
  "variables",
  "dashboard",
  "long-document",
  "dark-design",
  "mock-100vh",
  "wide-table",
  "half-styled",
  "opens-later",
  "follows-frame",
  "layers",
  "cards-report",
  "plan-badges",
  "compare-table",
  "timeline",
  "kpi-tiles",
  "flame-chart",
  "slides",
  "pricing",
  "diff-view",
  "form-mock",
  "svg-mixed",
  "bare-text",
  "code-only",
];
/** Those with a design meant as one: they start as Original. */
const OWN_DESIGN = ["dark-design", "mock-100vh"];
const THEMES = [LIGHT, DARK, OTHER_LIGHT, OTHER_DARK];
const label = (t: Theme) => `${t.scheme} ${t.mode}`;

/** "theme", "original", or "none" where no switch is offered. */
async function startsAs(page: Page) {
  const original = page.getByRole("button", { name: "Original" });
  if (!(await original.isVisible())) return "none";
  return (await original.getAttribute("aria-pressed")) === "true" ? "original" : "theme";
}

for (const kind of ["web", "public"] as const)
  for (const theme of kind === "web" ? THEMES : [LIGHT, DARK])
    test(`every sample page can be read in ${label(theme)}, with nothing left as a light block (${kind})`, async ({ page }) => {
      test.setTimeout(240_000);
      const wrong: string[] = [];
      const own: string[] = [];
      for (const name of SAMPLES) {
        const host = new Host(page, kind);
        await page.unrouteAll();
        await host.open([name], theme);
        if ((await startsAs(page)) === "original") {
          own.push(name);
          continue;
        }
        const { unreadable, blocks } = await host.agent().evaluate(audit, theme.mode === "dark");
        wrong.push(...[...unreadable, ...blocks].map((line) => `${name}: ${line}`));
      }
      expect(wrong).toEqual([]);
      expect(own).toEqual(OWN_DESIGN);
    });

// Pictures for the eye: each sample page in My theme and Original side by side, and one sheet of its My theme pictures.
if (SHOTS)
  for (const kind of ["web", "public"] as const)
    for (const width of [390, 1440])
      for (const name of SAMPLES)
        test(`pictures: ${kind} ${name} ${width}`, async ({ page }) => {
          test.setTimeout(240_000);
          const sheet = await page.context().newPage();
          const figure = (title: string, png: Buffer) =>
            `<figure style="margin:0"><figcaption style="font:13px/2 sans-serif">${title}</figcaption><img style="display:block" src="data:image/png;base64,${png.toString("base64")}"></figure>`;
          const compose = async (path: string, figures: string[], columns: number) => {
            await sheet.setContent(
              `<body style="margin:8px;background:#777;color:#fff"><div style="display:grid;grid-template-columns:repeat(${columns},max-content);gap:8px;align-items:start">${figures.join("")}</div>`,
            );
            const size = await sheet.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.scrollHeight] as const);
            await sheet.setViewportSize({ width: size[0], height: Math.min(size[1], 6000) });
            await sheet.screenshot({ path, fullPage: true });
          };
          for (const part of ["pairs", "sheets"]) mkdirSync(join(SHOTS, part), { recursive: true });
          const mine: string[] = [];
          for (const theme of kind === "web" ? THEMES : [LIGHT, DARK]) {
            const host = new Host(page, kind);
            await page.unrouteAll();
            await host.open([name], theme, width);
            const starts = await startsAs(page);
            const snap = async (tall: number) => {
              const box = (await page.locator("main").boundingBox())!;
              return page.screenshot({
                fullPage: true,
                clip: { x: 0, y: 0, width, height: Math.min(box.y + box.height, tall) },
                animations: "disabled",
              });
            };
            const choose = async (button: string) => {
              await page.getByRole("button", { name: button }).click();
              // Pictures only: the page answers within its next measure.
              await page.waitForTimeout(500);
              await host.shown();
            };
            const shots: Record<string, Buffer> = {};
            if (starts === "original") {
              shots.original = await snap(2400);
              await choose("My theme");
              shots.theme = await snap(2400);
            } else {
              shots.theme = await snap(2400);
              if (starts === "theme") await choose("Original");
              shots.original = await snap(2400);
            }
            await page.evaluate(() => localStorage.clear());
            const note = starts === "none" ? "no switch" : `starts as ${starts === "theme" ? "My theme" : "Original"}`;
            await compose(
              join(SHOTS, "pairs", `${kind}-${name}-${width}-${theme.scheme}-${theme.mode}.png`),
              [figure(`My theme: ${name}, ${label(theme)}, ${width} px (${note})`, shots.theme), figure("Original", shots.original)],
              2,
            );
            mine.push(figure(`${label(theme)} (${note})`, shots.theme));
          }
          await compose(join(SHOTS, "sheets", `${kind}-${name}-${width}.png`), mine, width === 390 ? 4 : 2);
        });
