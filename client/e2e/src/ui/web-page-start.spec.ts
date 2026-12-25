// The start page agents get from "cadenza templates web-page": a page made from it reads well in every theme, light
// and dark, in the app, on a copy's page and in a plain browser, and uses every variable the app offers.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { repoRoot } from "../paths.ts";
import { Host, LIGHT, DARK, OTHER_LIGHT, OTHER_DARK, SHOTS, styles, unreadable } from "./web-page-host.ts";

const guide = (JSON.parse(readFileSync(join(repoRoot, "internal/template/builtin/web-page.json"), "utf8")) as { guide: string }).guide;
const START = /```html\n([\s\S]*?)\n```/.exec(guide)![1]!;
// A page as an agent would make it from the start: every kind of thing the start styles.
const BODY = `<h1>Migration plan</h1><p>Text with a <a href="https://example.org">link</a>, <code>code</code> and a <span class="muted">muted</span> word.</p>
<h2>Steps</h2><div class="row"><div class="card"><h3>Copy</h3><p>Copy the tables.</p><b class="good">safe</b></div>
<div class="card"><h3>Switch</h3><p class="muted">Point the API at it.</p><b class="warn">needs a window</b></div>
<div class="card"><h3>Remove</h3><p>Drop the old tables.</p><b class="bad">can't be undone</b></div></div>
<table><tr><th>Service</th><th>State</th></tr><tr><td>api</td><td class="good">ok</td></tr><tr><td>worker</td><td class="bad">slow</td></tr></table>
<pre><code>retry_limit = 5</code></pre><blockquote>Nothing here needs a decision today.</blockquote><hr>
<label for="name">Name</label><input id="name" value="Ana"><p><select><option>One</option></select></p><textarea>Words</textarea>
<p><button>Cancel</button> <button class="primary">Save</button> <a class="button" href="#top">Top</a></p>`;
const PAGE = START.replace(/<body>[\s\S]*<\/body>/, `<body>${BODY}</body>`);
const paper = (bg: string) =>
  (/rgba?\(([^)]+)\)/.exec(bg)?.[1] ?? "255,255,255")
    .split(/[ ,/]+/)
    .slice(0, 3)
    .join(",");

test("the start page names every variable the app offers, each with a fallback", async ({ page }) => {
  const host = new Host(page, "web");
  host.extra["start.html"] = PAGE;
  await host.open(["start"], LIGHT);
  const offered = await host.agent().evaluate(() => document.head.querySelector("style")!.textContent!.match(/--cz-[a-z]+(?=:)/g)!);
  expect(offered.length).toBeGreaterThanOrEqual(13);
  for (const name of new Set(offered)) expect(START, name).toContain(`var(${name},`);
  // And none the app does not offer.
  for (const used of START.match(/--cz-[a-z]+/g)!) expect(offered, used).toContain(used);
});

for (const kind of ["web", "public"] as const)
  for (const theme of kind === "web" ? [LIGHT, DARK, OTHER_LIGHT, OTHER_DARK] : [LIGHT, DARK])
    test(`a page made from the start can be read in ${theme.scheme} ${theme.mode}, on the screen's own background (${kind})`, async ({
      page,
    }) => {
      const host = new Host(page, kind);
      host.extra["start.html"] = PAGE;
      await host.open(["start"], theme);
      const [around, inside] = [await host.around(), await host.inside()];
      expect(inside.bodyBg).toBe(around.bg);
      expect(inside.color).toBe(around.color);
      expect([inside.font, inside.size]).toEqual([around.font, around.size]);
      // The theme's own accent, which the app writes its links in, is held to the measure for large text and marks
      // (3 to 1); the start underlines links, so color is not all that tells them.
      const accent = paper((await styles(host.agent(), ["a|color"]))[0]!);
      const hard = await host.agent().evaluate(unreadable, paper(inside.bodyBg));
      expect(hard.filter((line) => !line.includes(` ${accent} on `))).toEqual([]);
      for (const line of hard) expect(Number(line.split(" = ")[1]), line).toBeGreaterThanOrEqual(3);
      expect((await styles(host.agent(), ["a|text-decoration-line"]))[0]).toBe("underline");
      expect(inside.fits).toBe(true);
      await expect(page.locator(".cz-page-line")).toBeHidden();
      await host.shot(`start-${kind}-${theme.scheme}-${theme.mode}`);
    });

for (const mode of ["light", "dark"] as const)
  test(`outside Cadenza the start page falls back to colors of its own, ${mode}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: mode });
    await page.setContent(PAGE);
    const bg = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    expect(bg).toBe(mode === "dark" ? "rgb(17, 17, 20)" : "rgb(255, 255, 255)");
    expect(await page.evaluate(unreadable, paper(bg))).toEqual([]);
    if (SHOTS) await page.screenshot({ path: join(SHOTS, `start-browser-${mode}.png`), fullPage: true });
  });
