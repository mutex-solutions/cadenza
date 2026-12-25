// What a web page in the reader's theme must get right beyond its boxes: drawings with classes and attributes, words
// straight in the body, a body with a height of its own, and a font alone.
import { expect, type Frame, test } from "@playwright/test";
import { Host, LIGHT, DARK, screenPart, rgbOf, light, contrast, styles, audit } from "./web-page-host.ts";

// A drawing as agents write them: classes, attributes and inline styles on the same shapes.
const DRAWING = `<!doctype html><style>body{background:#fff;color:#222}.loss{fill:#ef4444}.axis text{fill:#6b7280}.rule{stroke:#e5e7eb}</style>
<svg width="300" height="120"><defs><linearGradient id="g"><stop id="stop" offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#f1f5f9"/></linearGradient>
<symbol id="tag" viewBox="0 0 60 20"><rect width="60" height="20" fill="#fde68a"/></symbol></defs>
<rect id="classed" class="loss" width="50" height="50" fill="#fff"/>
<rect id="plain" x="60" width="50" height="50" fill="#fff" stroke="#e5e7eb"/>
<rect id="inline" class="loss" x="120" width="50" height="50" fill="#fff" style="fill:#7c3aed"/>
<line id="line" class="rule" x1="0" y1="60" x2="300" y2="60" stroke="#000"/>
<path id="cur" d="M0 70h300" stroke="currentColor"/>
<rect y="80" width="100" height="30" fill="url(#g)"/><text id="onramp" x="4" y="100" fill="#222">ramp</text>
<use href="#tag" x="120" y="80" width="60" height="20"/><text id="ontag" x="130" y="95" fill="#fff">tag</text>
<g class="axis"><text id="tick" x="200" y="100" fill="#000">tick</text></g>
<text id="white" x="65" y="30" fill="#fff">w</text></svg>`;
const DRAWING_ASKED = [
  "#classed|fill",
  "#plain|fill",
  "#plain|stroke",
  "#inline|fill",
  "#line|stroke",
  "#cur|stroke",
  "#stop|stop-color",
  "#onramp|fill",
  "#ontag|fill",
  "#tick|fill",
  "#white|fill",
  "body|color",
];
const drawn = async (frame: Frame) => {
  const got = await styles(frame, DRAWING_ASKED);
  return Object.fromEntries(DRAWING_ASKED.map((key, at) => [key.replace("|", " "), got[at]!])) as Record<string, string>;
};
const attrs = (frame: Frame) =>
  frame.evaluate(() =>
    ["plain|fill", "plain|stroke", "plain|style", "stop|stop-color", "classed|fill", "white|fill"].map((one) => {
      const [id, name] = one.split("|") as [string, string];
      return document.getElementById(id)!.getAttribute(name);
    }),
  );

const TALL = "<p>Báo cáo chuyển đổi thanh toán quý 4.</p>".repeat(120);

for (const kind of ["web", "public"] as const)
  test.describe(`${kind}: drawings, bare words and heights`, () => {
    test("in a drawing a class beats an attribute and an inline style beats both, as the page wrote them", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["drawing.html"] = DRAWING;
      await host.open(["drawing"], DARK);
      const dark = await drawn(host.agent());
      // A red mark stays red though its attribute says white; the inline color stays too.
      expect(dark["#classed fill"]).toBe("rgb(239, 68, 68)");
      expect(dark["#inline fill"]).toBe("rgb(124, 58, 237)");
      // An attribute alone is translated, where it stands: no style is added to the shape.
      expect(light(dark["#plain fill"]!)).toBeLessThan(0.4);
      expect(light(dark["#plain stroke"]!)).toBeLessThan(0.5);
      expect(light(dark["#stop stop-color"]!)).toBeLessThan(0.4);
      expect((await attrs(host.agent()))[2]).toBeNull();
      // The line's class gives a pale gray, which becomes the theme's line; its black attribute never shows.
      expect(light(dark["#line stroke"]!)).toBeLessThan(0.5);
      expect(dark["#cur stroke"]).toBe(dark["body color"]);
      // Letters are ink: white on a dark shape stays light, a label's class beats its attribute, and each can be read
      // on what is under it: a gradient, a shape that repeats another.
      expect(light(dark["#white fill"]!)).toBeGreaterThan(0.6);
      expect(light(dark["#tick fill"]!)).toBeLessThan(light(dark["#white fill"]!));
      expect(contrast(dark["#onramp fill"]!, dark["#stop stop-color"]!)).toBeGreaterThanOrEqual(4.5);
      expect(contrast(dark["#ontag fill"]!, "rgb(253, 230, 138)")).toBeGreaterThanOrEqual(4.5);
      expect(await host.agent().evaluate(audit, true)).toMatchObject({ unreadable: [] });

      await page.getByRole("button", { name: "Original" }).click();
      await expect.poll(async () => (await attrs(host.agent()))[0]).toBe("#fff");
      expect(await attrs(host.agent())).toEqual(["#fff", "#e5e7eb", null, "#ffffff", "#fff", "#fff"]);
      expect(await drawn(host.agent())).toMatchObject({
        "#classed fill": "rgb(239, 68, 68)",
        "#line stroke": "rgb(229, 231, 235)",
        "#ontag fill": "rgb(255, 255, 255)",
        "#tick fill": "rgb(107, 114, 128)",
      });
    });

    test("words that stand straight in the body can be read", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["words.html"] =
        '<!doctype html><body style="background:white;color:navy">Report <b>bold</b><div>Block <i>i</i> tail</div>' +
        '<font id="old" color="#666666">old</font><table id="box" bgcolor="#eeeeee"><tr><td>cell</td></tr></table>';
      await host.open(["words"], DARK);
      const { bodyBg, color } = await host.inside();
      expect(color).not.toBe("rgb(0, 0, 128)");
      expect(contrast(color, bodyBg)).toBeGreaterThanOrEqual(4.5);
      expect(await host.agent().evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });
      // A color in an attribute of the old kind stays a gray, and a table's own background goes dark.
      const old = async () => rgbOf((await styles(host.agent(), ["#old|color"]))[0]!);
      const [r, g, b] = await old();
      expect(Math.max(r, g, b) - Math.min(r, g, b)).toBeLessThan(40);
      expect(light((await styles(host.agent(), ["#box|background-color"]))[0]!)).toBeLessThan(0.4);
      await page.getByRole("button", { name: "Original" }).click();
      await expect.poll(async () => (await host.inside()).color).toBe("rgb(0, 0, 128)");
      expect(await old()).toEqual([102, 102, 102]);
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
      await host.open(["min", "follows-frame"], LIGHT);
      await expect.poll(async () => (await host.inside()).fits).toBe(true);
      expect((await host.box()).height).toBeGreaterThan(2000);
      // The short one is as tall as the place it was first given, with its margins, and scrolls nowhere.
      expect((await host.inside(1)).fits).toBe(true);
      expect(Math.round((await host.box(1)).height)).toBe(screenPart() + 16);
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

    test("a chart a script draws can be seen as its author made it, on a dark screen too", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["chart.html"] = "<!doctype html><h1>Errors</h1><canvas></canvas>";
      await host.open(["chart"], DARK);
      await expect(page.getByRole("button", { name: "Original" })).toBeVisible();
    });

    test("a page that only names a font gets the reader's, and Original gives its own back", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["type.html"] = "<!doctype html><style>pre{font-family:Courier}</style><pre>code</pre>";
      await host.open(["type"], DARK);
      const font = () => host.agent().evaluate(() => getComputedStyle(document.querySelector("pre")!).fontFamily);
      expect(await font()).not.toContain("Courier");
      await page.getByRole("button", { name: "Original" }).click();
      await expect.poll(font).toContain("Courier");
    });
  });

test("a page that changes all the time is not translated all the time", async ({ page }) => {
  const host = new Host(page, "web");
  // Its script counts the time our script spends on full passes, and turns one box on every frame.
  host.extra["busy.html"] = `<!doctype html><script>
let spent = 0;
const measure = performance.measure.bind(performance);
performance.measure = (name, how) => { if (name === "cz-look") spent += how.end - how.start; return measure(name, how); };
let since = 0, base = 0;
window.share = () => ({ spent: spent - base, ran: performance.now() - since });
addEventListener("load", () => {
  const box = document.getElementById("box");
  let n = 0;
  const turn = () => { box.style.background = n++ % 2 ? "#eee" : "#ddd"; requestAnimationFrame(turn); };
  turn();
  since = performance.now(); base = spent;
});
</script><div id="box" style="width:20px;height:20px"></div>${'<p style="color:#555;background:#fafafa">row <b style="color:#333">bold</b></p>'.repeat(3000)}`;
  await host.open(["busy"], DARK);
  const share = () => host.agent().evaluate(() => (window as unknown as { share: () => { spent: number; ran: number } }).share());
  await expect.poll(async () => (await share()).ran, { timeout: 20_000 }).toBeGreaterThan(3000);
  const { spent, ran } = await share();
  expect(spent).toBeGreaterThan(0);
  expect(spent / ran).toBeLessThan(0.2);
});
