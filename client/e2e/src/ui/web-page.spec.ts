// An agent's web page drawn in the page, in a real browser and without a server: the built viewer on a page with the
// web app's themes ("web") and on one with a copy page's policy ("public"). The pages are files in pages/, like those
// agents post.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Frame, test } from "@playwright/test";
import { e2eDir } from "../paths.ts";
import { Host, LIGHT, DARK, OTHER_LIGHT, OTHER_DARK, screenPart, rgbOf, light, contrast, styles, audit } from "./web-page-host.ts";

// A page as agents write them: white and grays, a few colors that mean something, system fonts.
const STYLED = `<!doctype html><html><head><style>
@font-face{font-family:"Brand";src:url(data:font/woff2;base64,d09GMgABAAAAAA) format("woff2")}
:root{--edge:#e5e7eb;--soft:#6b7280}
body{margin:0;padding:24px;background:#f7f7f8;color:#222;font-family:system-ui,-apple-system,"Segoe UI",sans-serif}
.card{background:#fff;border:1px solid var(--edge);border-radius:8px;padding:16px;box-shadow:0 1px 3px rgba(0,0,0,.2);transition:background-color 9s,color 9s}
.muted{color:var(--soft)}
.head{background:linear-gradient(#ffffff,#eeeeee);padding:8px}
.brand{background:#2563eb;color:#fff;padding:4px 8px}
.warn{color:#92400e}.ok{color:#60a5fa}.tile{border:1px solid #e2e8f0}
.big{font-size:40px;width:300px}
code{font-family:Menlo,Consolas,monospace}
.logo{font-family:"Brand",serif}.serif{font-family:Georgia,"Times New Roman",serif}
</style></head><body>
<div class="card"><p id="text">Text</p><p class="muted">Muted</p><p id="inline" style="color:#666;background:#fafafa">Inline</p>
<div class="head">Head</div><span class="brand">Brand</span><p class="warn">Warn</p><p class="ok">Fine</p><p class="big">Big</p>
<code>code</code> <span class="logo">Logo</span><p class="serif">Serif</p>
<svg width="120" height="40"><rect id="bar" width="60" height="20" fill="#3b82f6"/><rect id="rail" y="24" width="120" height="6" fill="#e5e7eb"/><text id="label" x="0" y="38" fill="#333">label</text><rect id="hot" x="60" width="60" height="20" fill="#fbbf24"/><text id="onhot" x="64" y="14" fill="#222">hot</text></svg>
<p class="tile">Tile</p>
</div></body></html>`;
const STYLED_ASKED = [
  "body|background-color",
  ".card|background-color",
  ".card|border-top-color",
  ".card|box-shadow",
  "#text|color",
  ".muted|color",
  "#inline|color",
  "#inline|background-color",
  ".head|background-image",
  ".brand|background-color",
  ".brand|color",
  ".warn|color",
  ".ok|color",
  ".big|font-size",
  ".big|width",
  "code|font-family",
  ".logo|font-family",
  ".serif|font-family",
  "body|font-family",
  "#bar|fill",
  "#rail|fill",
  "#label|fill",
  "#onhot|fill",
  ".tile|border-top-color",
];
const styled = async (frame: Frame) => {
  const got = await styles(frame, STYLED_ASKED);
  return Object.fromEntries(STYLED_ASKED.map((key, at) => [key.replace("|", " "), got[at]!])) as Record<string, string>;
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
    test("a plain report is as tall as what it shows, in the reader's colors and font, with no bar", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["report"], DARK);
      const [around, inside, box] = [await host.around(), await host.inside(), await host.box()];
      expect(inside.fits).toBe(true);
      expect(Math.abs(box.height - inside.need)).toBeLessThanOrEqual(1);
      expect(inside.bg).toBe(around.bg);
      expect(inside.color).toBe(around.color);
      expect(inside.font).toBe(around.font);
      expect(inside.size).toBe(around.size);
      expect(inside.scheme).toBe("dark");
      // No box, no bar: the frame is as wide as the text around it and nothing is offered under it.
      const above = (await page.locator("#above").boundingBox())!;
      expect(box.x).toBeCloseTo(above.x, 0);
      expect(box.width).toBeCloseTo(above.width, 0);
      await expect(page.locator(".cz-page-line")).toBeHidden();
      expect(await page.locator(".cz-webpage").evaluate((el) => getComputedStyle(el).borderTopWidth)).toBe("0px");
      // The text below follows right after it.
      const below = (await page.locator("#below").boundingBox())!;
      expect(below.y - (box.y + box.height)).toBeLessThan(40);
    });

    test("a change of theme reaches the open page without loading it again", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["opens-later"], LIGHT);
      const before = await host.inside();
      // What the reader did in the page: a mark on the document, and for a page whose scripts run, an open tab.
      await host.agent().evaluate(() => {
        document.title = "kept";
        (document.getElementById("note") as HTMLInputElement).value = "my words";
      });
      await host.setTheme(DARK);
      await expect.poll(async () => (await host.inside()).bg).not.toBe(before.bg);
      const [around, inside] = [await host.around(), await host.inside()];
      expect(inside.bg).toBe(around.bg);
      expect(inside.color).toBe(around.color);
      expect(inside.scheme).toBe("dark");
      expect(await host.agent().evaluate(() => [document.title, (document.getElementById("note") as HTMLInputElement).value])).toEqual([
        "kept",
        "my words",
      ]);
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

    test("a page with white boxes is in the reader's theme from the start, and the choice of Original is kept", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["half-styled"], DARK);
      const original = page.getByRole("button", { name: "Original" });
      const mine = page.getByRole("button", { name: "My theme" });
      await expect(mine).toHaveAttribute("aria-pressed", "true");
      expect((await host.inside()).bg).toBe((await host.around()).bg);
      expect(await host.agent().evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });
      expect((await host.inside()).fits).toBe(true);
      await original.click();
      await expect(original).toHaveAttribute("aria-pressed", "true");
      await expect
        .poll(() => styles(host.agent(), [".box|background-color", "body|color"]))
        .toEqual(["rgb(255, 255, 255)", "rgb(0, 0, 0)"]);
      expect(await page.locator(".cz-page iframe").evaluate((el) => getComputedStyle(el).backgroundColor)).toBe("rgb(255, 255, 255)");
      await page.reload();
      await host.shown();
      await expect(page.getByRole("button", { name: "Original" })).toHaveAttribute("aria-pressed", "true");
      expect(await styles(host.agent(), [".box|background-color"])).toEqual(["rgb(255, 255, 255)"]);
    });

    test("a background a page gives its body is the reader's in My theme, and fills its whole place in Original", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["dashboard"], DARK);
      await expect(page.getByRole("button", { name: "My theme" })).toHaveAttribute("aria-pressed", "true");
      expect((await host.inside()).bodyBg).toBe((await host.around()).bg);
      await page.getByRole("button", { name: "Original" }).click();
      // Nothing of ours is painted over the page: the browser spreads the body's color over the frame.
      await expect
        .poll(() =>
          host
            .agent()
            .evaluate(() => [getComputedStyle(document.documentElement).backgroundColor, getComputedStyle(document.body).backgroundColor]),
        )
        .toEqual(["rgba(0, 0, 0, 0)", "rgb(243, 245, 249)"]);
    });

    test("grays become the theme's in their order, colors with meaning stay, and another theme starts from the page again", async ({
      page,
    }) => {
      const host = new Host(page, kind);
      host.extra["styled.html"] = STYLED;
      await host.open(["styled"], DARK);
      const around = await host.around();
      const dark = await styled(host.agent());
      // The page's own background is the screen's; a card stays apart from it, at once though the page animates its
      // colors; lines and text keep their order.
      expect(dark["body background-color"]).toBe(around.bg);
      expect(dark[".card background-color"]).not.toBe(around.bg);
      expect(light(dark[".card background-color"]!)).toBeLessThan(0.4);
      expect(light(dark[".card border-top-color"]!)).toBeLessThan(0.5);
      expect(dark[".card border-top-color"]).not.toBe(dark[".card background-color"]);
      const [text, muted] = [
        contrast(dark["#text color"]!, dark[".card background-color"]!),
        contrast(dark[".muted color"]!, dark[".card background-color"]!),
      ];
      expect(muted).toBeGreaterThanOrEqual(4.5);
      expect(text).toBeGreaterThan(muted);
      // Inline styles, variables and gradients alike.
      expect(light(dark["#inline background-color"]!)).toBeLessThan(0.4);
      expect(contrast(dark["#inline color"]!, dark["#inline background-color"]!)).toBeGreaterThanOrEqual(4.5);
      expect(dark[".head background-image"]).not.toContain("255, 255, 255");
      // A dark shadow, a brand color and a drawing's colors stay; the drawing's grays follow.
      expect(dark[".card box-shadow"]).toContain("rgba(0, 0, 0, 0.2)");
      expect(dark[".brand background-color"]).toBe("rgb(37, 99, 235)");
      expect(light(dark[".brand color"]!)).toBeGreaterThan(0.8);
      expect(dark["#bar fill"]).toBe("rgb(59, 130, 246)");
      expect(light(dark["#rail fill"]!)).toBeLessThan(0.5);
      expect(light(dark["#label fill"]!)).toBeGreaterThan(0.6);
      // A label on a colored shape is judged against that shape, and a faintly tinted line is a line.
      expect(contrast(dark["#onhot fill"]!, "rgb(251, 191, 36)")).toBeGreaterThanOrEqual(4.5);
      expect(light(dark[".tile border-top-color"]!)).toBeLessThan(0.5);
      // A color that reads well stays as it is; one that would not is moved in lightness only.
      expect(dark[".ok color"]).toBe("rgb(96, 165, 250)");
      expect(dark[".warn color"]).not.toBe("rgb(146, 64, 14)");
      expect(contrast(dark[".warn color"]!, dark[".card background-color"]!)).toBeGreaterThanOrEqual(4.5);
      const [r, g, b] = rgbOf(dark[".warn color"]!);
      expect(r > g && g > b).toBe(true);
      // Fonts are the reader's, a font the page brought stays; sizes and layout stay.
      expect(dark["body font-family"]).toBe(around.font);
      expect(dark[".serif font-family"]).toBe(around.font);
      expect(dark["code font-family"]).not.toContain("Menlo");
      expect(dark["code font-family"]).toBe(
        await host.agent().evaluate(() => getComputedStyle(document.documentElement).getPropertyValue("--cz-mono").trim()),
      );
      expect(dark[".logo font-family"]).toContain("Brand");
      expect([dark[".big font-size"], dark[".big width"]]).toEqual(["40px", "300px"]);
      expect(await host.agent().evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });

      // Another theme while the page is open: light, then another dark one.
      await host.setTheme(OTHER_LIGHT);
      await expect.poll(async () => light((await styled(host.agent()))[".card background-color"]!)).toBeGreaterThan(0.7);
      const sun = await styled(host.agent());
      expect(sun["body background-color"]).toBe((await host.around()).bg);
      expect(sun[".warn color"]).toBe("rgb(146, 64, 14)");
      expect(sun[".ok color"]).not.toBe("rgb(96, 165, 250)");
      expect(await host.agent().evaluate(audit, false)).toMatchObject({ unreadable: [] });
      await host.setTheme(OTHER_DARK);
      await expect.poll(async () => light((await styled(host.agent()))[".card background-color"]!)).toBeLessThan(0.4);
      // A copy's page has one dark look; the app has several.
      if (kind === "web") expect((await styled(host.agent()))[".card background-color"]).not.toBe(dark[".card background-color"]);
    });

    test("Original brings every value of the page back, and My theme translates it again", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["styled.html"] = STYLED;
      await host.open(["styled"], DARK);
      await page.getByRole("button", { name: "Original" }).click();
      await expect.poll(async () => (await styled(host.agent()))["body background-color"]).toBe("rgb(247, 247, 248)");
      expect(await styled(host.agent())).toMatchObject({
        ".card background-color": "rgb(255, 255, 255)",
        ".card border-top-color": "rgb(229, 231, 235)",
        "#text color": "rgb(34, 34, 34)",
        ".muted color": "rgb(107, 114, 128)",
        "#inline color": "rgb(102, 102, 102)",
        "#inline background-color": "rgb(250, 250, 250)",
        ".head background-image": "linear-gradient(rgb(255, 255, 255), rgb(238, 238, 238))",
        ".brand color": "rgb(255, 255, 255)",
        ".warn color": "rgb(146, 64, 14)",
        ".ok color": "rgb(96, 165, 250)",
        "#rail fill": "rgb(229, 231, 235)",
        "#label fill": "rgb(51, 51, 51)",
        "#onhot fill": "rgb(34, 34, 34)",
      });
      const plain = await styled(host.agent());
      expect(plain["code font-family"]).toContain("Menlo");
      expect(plain["body font-family"]).toContain("system-ui");
      expect(await host.agent().evaluate(() => document.getElementById("inline")!.getAttribute("style"))).not.toContain("important");
      await page.getByRole("button", { name: "My theme" }).click();
      await expect.poll(async () => light((await styled(host.agent()))[".card background-color"]!)).toBeLessThan(0.4);
    });

    test("a page with a design meant as one starts as Original and is left alone, until the reader asks for My theme", async ({ page }) => {
      const host = new Host(page, kind);
      for (const [name, [html]] of Object.entries(DESIGNS)) host.extra[`${name}.html`] = html;
      const names = Object.keys(DESIGNS);
      await host.open(names, DARK);
      await expect(page.getByRole("button", { name: "Original" })).toHaveCount(names.length);
      for (const [n, name] of names.entries()) {
        // Rules of its own for light and dark follow the device. Where that is dark like the reader's screen (a copy's
        // page here) the page is left to them; in the app, on a light device with a dark theme, it is translated.
        if (name === "both" && kind === "web") {
          await expect(page.getByRole("button", { name: "My theme" }).nth(n)).toHaveAttribute("aria-pressed", "true");
          expect((await host.inside(n)).bodyBg).toBe((await host.around()).bg);
          continue;
        }
        await expect(page.getByRole("button", { name: "Original" }).nth(n), name).toHaveAttribute("aria-pressed", "true");
        expect((await host.inside(n)).bodyBg, name).toBe(name === "both" ? "rgb(17, 17, 17)" : DESIGNS[name]![1]);
      }
      await page.getByRole("button", { name: "My theme" }).first().click();
      await expect.poll(async () => (await host.inside(0)).bodyBg).toBe((await host.around()).bg);
      expect(await host.agent(0).evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });
    });

    test("a page with its own design keeps it, and one in cascade layers is translated and comes back whole", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["dark-design", "layers"], LIGHT);
      expect((await host.inside(0)).bg).toBe("rgb(11, 16, 32)");
      await expect(page.getByRole("button", { name: "Original" })).toHaveCount(2);
      await expect(page.getByRole("button", { name: "Original" }).first()).toHaveAttribute("aria-pressed", "true");
      await expect(page.getByRole("button", { name: "My theme" }).nth(1)).toHaveAttribute("aria-pressed", "true");
      expect((await host.inside(1)).bodyBg).toBe((await host.around()).bg);
      await page.getByRole("button", { name: "Original" }).nth(1).click();
      await expect.poll(async () => (await host.inside(1)).bodyBg).toBe("rgb(253, 246, 227)");
      expect((await host.inside(1)).color).toBe("rgb(7, 54, 66)");
    });

    test("a page of three thousand elements is translated in a few frames of time", async ({ page }) => {
      const host = new Host(page, kind);
      const rules = Array.from(
        { length: 40 },
        (_, i) => `.c${i}{background:#${(255 - i).toString(16).repeat(3)};color:#${(30 + i).toString(16).repeat(3)};border:1px solid #ddd}`,
      );
      const rows = Array.from(
        { length: 1000 },
        (_, i) => `<div class="c${i % 40}"${i % 4 ? "" : ' style="color:#555;background:#fafafa"'}><span>row ${i}</span><b>${i}</b></div>`,
      );
      host.extra["many.html"] =
        `<!doctype html><style>body{background:#fff;color:#222;font-family:system-ui}${rules.join("")}</style>${rows.join("")}`;
      await host.open(["many"], DARK);
      expect(await host.agent().evaluate(() => document.querySelectorAll("*").length)).toBeGreaterThan(3000);
      const { took, blocks, unreadable } = await host.agent().evaluate(audit, true);
      expect([blocks, unreadable]).toEqual([[], []]);
      // The best of a few times says what the work costs, whatever else the machine is doing.
      const times = [took];
      for (const theme of [LIGHT, DARK, LIGHT, DARK]) {
        const before = (await host.inside()).bodyBg;
        await host.setTheme(theme);
        await expect.poll(async () => (await host.inside()).bodyBg).not.toBe(before);
        times.push((await host.agent().evaluate(audit, false)).took);
      }
      expect(Math.min(...times)).toBeGreaterThan(0);
      // Two frames of time on a quiet machine (12 to 26 ms measured); the limit leaves room for a busy one.
      expect(Math.min(...times)).toBeLessThan(100);
    });

    test("a page that uses the variables is always in the reader's theme", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["variables"], OTHER_DARK);
      await expect(page.locator(".cz-page-line")).toBeHidden();
      const card = await host.agent().evaluate(() => getComputedStyle(document.querySelector(".card")!).backgroundColor);
      const surface = await page.evaluate(() => {
        const probe = document.createElement("span");
        probe.style.color = "var(--_surface)";
        document.querySelector(".cz-page")!.append(probe);
        const color = getComputedStyle(probe).color;
        probe.remove();
        return color;
      });
      expect(card).toBe(surface);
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
        await host.setTheme(LIGHT);
        await expect.poll(async () => (await host.inside()).scheme).toBe("light");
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
  await host.open(["report"], LIGHT);
  await expect
    .poll(() =>
      host
        .agent()
        .evaluate(() => [...document.fonts].filter((f) => f.family.includes("Geist Variable")).map((f) => `${f.unicodeRange} ${f.status}`)),
    )
    .toEqual(["U+0-FF loaded"]);
  // The page drew its text with it, and asked the network for nothing.
  expect(await host.agent().evaluate(() => document.fonts.check('16px "Geist Variable"'))).toBe(true);
});

test("what a page's script adds later is translated too", async ({ page }) => {
  const host = new Host(page, "web");
  host.extra["later.html"] = `<!doctype html><style>body{background:#fff;color:#222}</style><button>Add</button><script>
    document.querySelector("button").onclick = () => {
      const style = document.createElement("style");
      style.textContent = ".late{background:#fff;color:#333;padding:8px}";
      document.head.append(style);
      document.body.insertAdjacentHTML("beforeend", '<p class="late" id="late">By a rule</p><p id="own" style="background:#f5f5f5;color:#111">By its own style</p>');
    };
  </script>`;
  await host.open(["later"], DARK);
  await host.agent().locator("button").click();
  await expect
    .poll(async () => (await styles(host.agent(), ["#late|background-color", "#own|background-color"])).map(light).every((l) => l < 0.4))
    .toBe(true);
  expect(await host.agent().evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });
});

for (const [name, wanted] of [
  ["white", "theme"],
  ["navy", "original"],
] as const)
  test(`a ${name} page is never seen in another look first`, async ({ page }) => {
    const host = new Host(page, "web");
    // The page notes what it looks like at every frame; the app's page notes when it showed it.
    const notes = `<script>window.seen = []; (function tick() {
      if (document.body) seen.push([Date.now(), getComputedStyle(document.body).backgroundColor, getComputedStyle(document.documentElement).getPropertyValue("--cz-theme").trim()]);
      requestAnimationFrame(tick);
    })();</script>`;
    host.extra[`${name}.html`] =
      name === "white" ? `<!doctype html><style>body{background:#fff;color:#222}</style><h1>White</h1>${notes}` : DESIGNS.navy![0] + notes;
    await page.addInitScript(() => {
      new MutationObserver(() => {
        const wrap = document.querySelector(".cz-page");
        const w = window as unknown as { shownAt?: number };
        if (wrap && !wrap.classList.contains("cz-measuring") && wrap.querySelector("iframe") && !w.shownAt) w.shownAt = Date.now();
      }).observe(document, { subtree: true, childList: true, attributes: true, attributeFilter: ["class"] });
    });
    await host.open([name], DARK);
    const shownAt = await page.evaluate(() => (window as unknown as { shownAt: number }).shownAt);
    await expect
      .poll(() => host.agent().evaluate((t) => (window as unknown as { seen: [number][] }).seen.some((s) => s[0] > t), shownAt))
      .toBe(true);
    const seen = await host.agent().evaluate(() => (window as unknown as { seen: [number, string, string][] }).seen);
    const after = seen.filter(([at]) => at >= shownAt);
    expect(shownAt).toBeGreaterThan(0);
    if (wanted === "theme") expect(after.filter(([, bg]) => bg === "rgb(255, 255, 255)")).toEqual([]);
    else expect(after.filter(([, bg, mark]) => mark !== "" || bg !== "rgb(11, 16, 32)")).toEqual([]);
  });
