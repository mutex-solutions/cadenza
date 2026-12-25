// A web page drawn in the page: how its height is followed, and what goes into its frame.
import { afterEach, describe, expect, it, vi } from "vitest";
import { fontCss, inPage, lookCss, readLook, safeColor, safeFont, type Look } from "./inpage.ts";
import { PageHeight } from "./page-height.ts";
import type { InPageArgs, PageLookName } from "../types.ts";

const LOOK: Look = {
  colors: {
    bg: "rgb(9, 9, 11)",
    surface: "rgb(30, 30, 33)",
    line: "rgb(47, 47, 51)",
    text: "rgb(233, 233, 238)",
    muted: "rgb(126, 126, 137)",
    accent: "rgb(165, 148, 255)",
    good: "rgb(89, 196, 139)",
    bad: "rgb(242, 118, 110)",
    warn: "rgb(227, 168, 78)",
  },
  font: '"Geist Variable", system-ui, sans-serif',
  mono: '"Geist Mono Variable", ui-monospace, monospace',
  size: 17,
  line: 27,
  radius: "8px",
  dark: true,
};

describe("following the height", () => {
  it("takes the height the page asks for, then is quiet", () => {
    const h = new PageHeight(600);
    expect(h.take(1830.4, 600, 0)).toEqual({ height: 1830 });
    expect(h.take(1830, 1830, 5)).toEqual({ settled: true });
    expect(h.height).toBe(1830);
  });

  it("knows a page that fills the frame it was given, until the page gets a height of its own", () => {
    const h = new PageHeight(600);
    expect(h.take(600, 600, 0)).toEqual({ settled: true });
    expect(h.filled).toBe(true);
    // The device was turned: the screen part, and the frame with it, has another height.
    expect(h.take(400, 400, 1)).toEqual({ settled: true });
    expect(h.take(900, 400, 2)).toEqual({ height: 900 });
    expect(h.take(900, 900, 3)).toEqual({ settled: true });
    expect(h.filled).toBe(false);
  });

  it("gets shorter with the page", () => {
    const h = new PageHeight(600);
    expect(h.take(220, 600, 0)).toEqual({ height: 220 });
    expect(h.take(220, 220, 1)).toEqual({ settled: true });
  });

  it("ignores a measure taken before the frame had its height, and anything that is no number", () => {
    const h = new PageHeight(600);
    h.take(900, 600, 0);
    expect(h.take(1200, 600, 1)).toEqual({});
    for (const bad of [NaN, Infinity, "900", null, undefined, {}]) expect(h.take(bad, 900, 2)).toEqual({});
    expect(h.take(900, bad(), 2)).toEqual({});
    expect(h.height).toBe(900);
    function bad() {
      return "900" as unknown;
    }
  });

  it("stops following a page that is always a little taller than its frame", () => {
    const h = new PageHeight(600);
    expect(h.take(616, 600, 0)).toEqual({ height: 616 });
    expect(h.take(632, 616, 1)).toEqual({ height: 632 });
    expect(h.take(648, 632, 2)).toEqual({ height: 648 });
    // Height 0: back to the height of the screen part, which the styles know.
    expect(h.take(664, 648, 3)).toEqual({ height: 0, settled: true });
    expect(h.fixed).toBe(true);
    expect(h.take(5000, 600, 4)).toEqual({});
  });

  it("stops following a page that is always half its frame, before it is gone", () => {
    const h = new PageHeight(600);
    const steps = [h.take(300, 600, 0), h.take(150, 300, 1), h.take(75, 150, 2), h.take(38, 75, 3)];
    expect(steps.at(-1)).toEqual({ height: 0, settled: true });
    expect(h.fixed).toBe(true);
  });

  it("goes on following a page that grows by itself, time after time", () => {
    const h = new PageHeight(600);
    let at = 600;
    for (let i = 1; i <= 12; i++) {
      // The page is quiet at the height it got, and grows later.
      expect(h.take(at, at, i * 1000)).toEqual(i === 1 ? { settled: true } : { settled: true });
      expect(h.take(at + 200, at, i * 1000 + 500)).toEqual({ height: at + 200 });
      at += 200;
    }
    expect(h.fixed).toBe(false);
  });

  it("never draws a page taller than the limit or lower than a line", () => {
    const tall = new PageHeight(600);
    expect(tall.take(80_000, 600, 0)).toEqual({ height: 50_000 });
    expect(tall.capped).toBe(true);
    expect(tall.take(80_000, 50_000, 1)).toEqual({ settled: true });
    expect(tall.fixed).toBe(false);
    const low = new PageHeight(600);
    expect(low.take(3, 600, 0)).toEqual({ height: 40 });
    expect(low.take(3, 40, 1)).toEqual({ settled: true });
  });

  it("lets a page change its height twenty times in ten seconds, then makes it wait", () => {
    const h = new PageHeight(600);
    let at = 600;
    // Each change at a quiet moment, so it is the page that grows.
    for (let i = 0; i < 20; i++) {
      h.take(at, at, i);
      expect(h.take(at + 10, at, i)).toEqual({ height: at + 10 });
      at += 10;
    }
    h.take(at, at, 30);
    expect(h.take(at + 10, at, 30)).toEqual({ wait: 9970, settled: true });
    expect(h.take(at + 500, at, 40)).toEqual({ wait: 9960, settled: true });
    expect(h.height).toBe(at);
    // Only the last height asked for is applied when the time is over.
    expect(h.flush(10_001)).toEqual({ height: at + 500 });
    expect(h.flush(10_002)).toEqual({});
  });
});

describe("what goes into the frame", () => {
  it("passes on colors only as a browser writes them", () => {
    for (const ok of ["rgb(9, 9, 11)", "rgba(0, 0, 0, 0.5)", "#fff", "#0b6bcbff", "color(srgb 0.1 0.2 0.3 / 0.5)", "oklch(60% 0.1 240)"])
      expect(safeColor(ok, "x")).toBe(ok);
    for (const bad of [
      "",
      "red;}</style><script>",
      "url(https://x.test/a)",
      "var(--secret)",
      "rgb(1,2,3);background:url(x)",
      "expression(1)",
      "rgb(1,2,3)}*{x:y",
    ])
      expect(safeColor(bad, "#000")).toBe("#000");
  });

  it("passes on font names only", () => {
    expect(safeFont('"Geist Variable", system-ui, sans-serif', "x")).toBe('"Geist Variable", system-ui, sans-serif');
    expect(safeFont("a;}</style><b>{url(x)}", "x")).toMatch(/^[a-z]+$/);
    expect(safeFont("", "serif")).toBe("serif");
    expect(safeFont("a".repeat(500), "serif")).toBe("serif");
  });

  it("writes the look as variables and as rules that weigh nothing", () => {
    const css = lookCss(LOOK, false);
    expect(css).toContain("--cz-bg:rgb(9, 9, 11)");
    for (const name of ["surface", "line", "text", "muted", "accent", "good", "bad", "warn", "font", "mono", "radius"])
      expect(css).toContain(`--cz-${name}:`);
    expect(css).toContain("color-scheme:dark");
    expect(css).toContain("font:17px/27px var(--cz-font)");
    // Every rule but the one that stops scrolling is in the layer, and names its element inside :where().
    const [layer, rest] = [css.slice(0, css.lastIndexOf("}}") + 2), css.slice(css.lastIndexOf("}}") + 2)];
    expect(layer.startsWith("@layer cz-base{")).toBe(true);
    expect(rest).toBe("html[data-cz-fit]{overflow-y:hidden!important}");
    const selectors = layer
      .slice("@layer cz-base{".length, -1)
      .split("}")
      .filter(Boolean)
      .map((rule) => rule.split("{")[0]!);
    expect(selectors.length).toBeGreaterThan(8);
    for (const s of selectors) expect(s).toMatch(/^:where\([a-z0-9:,()[\]]+\)$/);
  });

  it("gives Original the browser's light page, and the variables in plain light colors", () => {
    const css = lookCss(LOOK, true, "@font-face{font-family:x}");
    expect(css).not.toContain("--cz-theme");
    expect(css).not.toContain("rgb(9, 9, 11)");
    expect(css).not.toContain("@font-face");
    expect(css).toContain("--cz-bg:#fff");
    expect(css).toContain("color-scheme:light");
    // No background of ours on the page itself: one the page gives its body fills the whole frame.
    expect(css).not.toContain("background");
  });

  it("takes the background from what is painted behind the page", () => {
    const outer = document.createElement("div");
    outer.style.backgroundColor = "rgb(1, 2, 3)";
    const box = document.createElement("div");
    outer.append(box);
    document.body.append(outer);
    expect(readLook(box).colors.bg).toBe("rgb(1, 2, 3)");
    outer.style.backgroundColor = "rgba(0, 0, 0, 0)";
    expect(readLook(box).colors.bg).not.toBe("rgba(0, 0, 0, 0)");
    outer.remove();
  });

  it("reads a look that is safe whatever the styles around say", () => {
    const box = document.createElement("div");
    document.body.append(box);
    const look = readLook(box);
    for (const c of Object.values(look.colors)) expect(safeColor(c, "")).toBe(c);
    expect(look.size).toBeGreaterThanOrEqual(8);
    expect(look.line).toBeGreaterThanOrEqual(look.size);
    expect(box.children).toHaveLength(0);
    box.remove();
  });
});

describe("the reader's fonts", () => {
  const face = (css: Record<string, string>) => ({
    cssText: `@font-face { ${Object.entries(css)
      .map(([k, v]) => `${k}: ${v};`)
      .join(" ")} }`,
    style: { getPropertyValue: (name: string) => css[name] ?? "" },
  });
  const doc = (rules: unknown[]) =>
    ({
      defaultView: window,
      baseURI: "https://app.test/",
      styleSheets: [
        { href: "https://app.test/assets/app.css", cssRules: rules },
        {
          get cssRules() {
            throw new Error("elsewhere");
          },
        },
      ],
    }) as unknown as Document;
  const font = () => Promise.resolve(new Blob(["font"], { type: "font/woff2" }));

  it("hands over the loaded files of the reader's families as data, and nothing else", async () => {
    const load = vi.fn(font);
    const css = await fontCss(
      doc([
        face({
          "font-family": '"Geist Variable"',
          src: 'url(./geist-latin.woff2) format("woff2")',
          "font-weight": "100 900",
          "unicode-range": "U+0-FF",
        }),
        face({
          "font-family": '"Geist Variable"',
          src: "url(./geist-cyrillic.woff2)",
          "font-weight": "100 900",
          "unicode-range": "U+400-4FF",
        }),
        face({ "font-family": '"Geist Variable"', src: "url(./geist-italic.woff2)", "font-style": "italic", "unicode-range": "U+0-FF" }),
        face({ "font-family": '"Other Font"', src: "url(./other.woff2)", "unicode-range": "U+0-FF" }),
        face({ "font-family": '"Geist Mono Variable"', src: 'local("Menlo")', "size-adjust": "100%" }),
      ]),
      LOOK,
      (_family, range) => range === "U+0-FF",
      load,
    );
    expect(load).toHaveBeenCalledExactlyOnceWith("https://app.test/assets/geist-latin.woff2");
    expect(css).toContain(
      '@font-face{font-family:"Geist Variable";src:url(data:font/woff2;base64,Zm9udA==);font-weight:100 900;font-style:normal;font-display:swap;unicode-range:U+0-FF}',
    );
    expect(css).toContain('local("Menlo")');
    expect(css).not.toContain("Other Font");
    expect(css).not.toContain("http");
  });

  it("is empty when a file can't be read, and stops at 400 KB", async () => {
    const rules = [
      face({ "font-family": '"Geist Variable"', src: "url(a.woff2)" }),
      face({ "font-family": '"Geist Variable"', src: "url(b.woff2)" }),
    ];
    expect(
      await fontCss(
        doc(rules),
        LOOK,
        () => true,
        () => Promise.reject(new Error("offline")),
      ),
    ).toBe("");
    const big = () => Promise.resolve(new Blob([new Uint8Array(300 * 1024)], { type: "font/woff2" }));
    expect((await fontCss(doc(rules), LOOK, () => true, big)).split("@font-face").length - 1).toBe(1);
  });
});

describe("one page", () => {
  afterEach(() => vi.useRealTimers());

  function page(kept?: PageLookName, scroller?: InPageArgs["scroller"]) {
    const wrap = document.createElement("div");
    wrap.className = "cz-page cz-measuring";
    wrap.innerHTML = '<p class="cz-loading">Loading page…</p>';
    const frame = document.createElement("iframe");
    frame.getBoundingClientRect = () => ({ height: 600 }) as DOMRect;
    const line = document.createElement("div");
    const full = document.createElement("button");
    line.append(full);
    const box = document.createElement("div");
    box.append(wrap, line);
    document.body.append(box);
    const post = vi.fn<(m: object) => void>();
    const store = { get: vi.fn(() => kept), set: vi.fn() };
    const args: InPageArgs = {
      doc: document,
      wrap,
      frame,
      line,
      full,
      sha: "abc",
      post,
      store,
      cleanups: [],
      ...(scroller ? { scroller } : {}),
    };
    const p = inPage(args);
    const first = p.css();
    wrap.append(frame);
    p.placed();
    const button = (name: string) => [...line.querySelectorAll("button")].find((b) => b.textContent === name)!;
    return { p, wrap, line, full, post, store, first, button, args, box };
  }

  it("shows the page when its height is quiet, with no line under it", () => {
    const { p, wrap, line, post } = page();
    p.say({ want: 900, at: 600, wide: false, own: false });
    expect(wrap.style.getPropertyValue("--cz-page-h")).toBe("900px");
    expect(wrap.classList.contains("cz-measuring")).toBe(true);
    expect(post).toHaveBeenLastCalledWith({ at: 900 });
    p.say({ want: 900, at: 900, wide: false, own: false });
    expect(wrap.classList.contains("cz-measuring")).toBe(false);
    expect(wrap.querySelector(".cz-loading")).toBeNull();
    expect(line.hidden).toBe(true);
  });

  it("shows a page that never says its height after a moment, as it is", () => {
    vi.useFakeTimers();
    const { wrap } = page();
    vi.advanceTimersByTime(1499);
    expect(wrap.classList.contains("cz-measuring")).toBe(true);
    vi.advanceTimersByTime(1);
    expect(wrap.classList.contains("cz-measuring")).toBe(false);
  });

  it("offers the switch for a page with colors of its own, which stays in the reader's theme", () => {
    const { p, line, post, button, wrap } = page();
    p.say({ want: 600, at: 600, wide: false, own: false, colors: true });
    expect(line.hidden).toBe(false);
    expect(button("My theme").getAttribute("aria-pressed")).toBe("true");
    expect(post.mock.calls.filter(([m]) => "css" in m)).toHaveLength(0);
    expect(wrap.classList.contains("cz-measuring")).toBe(false);
  });

  it("shows a page with a design of its own as Original, once, and offers the switch", () => {
    const { p, line, post, button, first, store, wrap } = page();
    expect(first).toContain("--cz-theme:1");
    p.say({ want: 600, at: 600, wide: false, own: true });
    // Not seen in the reader's theme first: it is shown when it answers in its own look.
    expect(wrap.classList.contains("cz-measuring")).toBe(true);
    p.say({ want: 600, at: 600, wide: false, own: true });
    expect(wrap.classList.contains("cz-measuring")).toBe(false);
    const css = post.mock.calls.map(([m]) => (m as { css?: string }).css).filter((c) => c !== undefined);
    expect(css).toHaveLength(1);
    expect(css[0]).not.toContain("--cz-theme");
    expect(line.hidden).toBe(false);
    expect(button("Original").getAttribute("aria-pressed")).toBe("true");
    expect(button("My theme").getAttribute("aria-pressed")).toBe("false");
    // Nothing was chosen, so nothing is kept.
    expect(store.set).not.toHaveBeenCalled();
    button("My theme").click();
    expect(store.set).toHaveBeenCalledExactlyOnceWith("abc", "theme");
    // The mark says the reader asked for it, so the page's design is no reason to leave it alone.
    expect(post).toHaveBeenLastCalledWith({ css: first.replace("--cz-theme:1", "--cz-theme:2") });
    // It stays the reader's choice, whatever the page says later.
    p.say({ want: 600, at: 600, wide: false, own: true });
    expect(button("My theme").getAttribute("aria-pressed")).toBe("true");
    expect(post.mock.calls.filter(([m]) => "css" in m)).toHaveLength(2);
  });

  it("starts with what the reader chose for this page before", () => {
    const original = page("original");
    expect(original.first).not.toContain("--cz-theme");
    expect(original.args.frame.style.background).toMatch(/#fff|rgb\(255, 255, 255\)/);
    original.button("My theme").click();
    expect(original.args.frame.style.background).toBe("");
    expect(original.store.get).toHaveBeenCalledWith("abc");
    expect(original.line.hidden).toBe(false);
    const mine = page("theme");
    expect(mine.first).toContain("--cz-theme:2");
    mine.p.say({ want: 600, at: 600, own: true });
    expect(mine.post.mock.calls.filter(([m]) => "css" in m)).toHaveLength(0);
  });

  it("offers Full screen for a page that is wider than the column or scrolls inside", () => {
    const wide = page();
    wide.p.say({ want: 600, at: 600, wide: true, own: false });
    expect(wide.line.hidden).toBe(false);
    expect(wide.full.hidden).toBe(false);
    const bound = page();
    for (const [want, at] of [
      [616, 600],
      [632, 616],
      [648, 632],
      [664, 648],
    ] as const)
      bound.p.say({ want, at, wide: false, own: false });
    expect(bound.wrap.style.getPropertyValue("--cz-page-h")).toBe("");
    expect(bound.full.hidden).toBe(false);
    expect(bound.post).toHaveBeenCalledWith({ fit: false });
    expect(bound.wrap.classList.contains("cz-measuring")).toBe(false);
  });

  it("lets the page scroll inside in full screen and follows it again after", () => {
    const { p, post, wrap } = page();
    p.say({ want: 900, at: 600 });
    p.full(true);
    expect(post).toHaveBeenLastCalledWith({ fit: false });
    p.say({ want: 2000, at: 800 });
    expect(wrap.style.getPropertyValue("--cz-page-h")).toBe("900px");
    p.full(false);
    expect(post).toHaveBeenLastCalledWith({ fit: true });
  });

  it("shows a design of its own with its first answer, also when that asks for another height", () => {
    const { p, wrap } = page();
    p.say({ want: 600, at: 600, own: true });
    expect(wrap.classList.contains("cz-measuring")).toBe(true);
    p.say({ want: 616, at: 600, own: true });
    expect(wrap.classList.contains("cz-measuring")).toBe(false);
  });

  it("offers Full screen for a page as tall as its place, not for one that is only nearly so", () => {
    const screen = page();
    screen.p.say({ want: 600, at: 600 });
    expect(screen.full.hidden).toBe(false);
    const nearly = page();
    nearly.p.say({ want: 600, at: 600, snug: true });
    expect(nearly.full.hidden).toBe(true);
    expect(nearly.line.hidden).toBe(true);
    expect(nearly.wrap.classList.contains("cz-measuring")).toBe(false);
  });

  it("shows a page that fills the screen at once, a design of its own when it answers in its look", () => {
    const plain = page();
    plain.p.say({ want: 900, at: 600 });
    expect(plain.wrap.classList.contains("cz-measuring")).toBe(true);
    plain.p.full(true);
    expect(plain.wrap.classList.contains("cz-measuring")).toBe(false);

    const own = page();
    own.p.say({ want: 600, at: 600, own: true });
    own.p.full(true);
    expect(own.wrap.classList.contains("cz-measuring")).toBe(true);
    own.p.say({ want: 600, at: 600, own: true });
    expect(own.wrap.classList.contains("cz-measuring")).toBe(false);
  });

  it("gives a page with a layer over its whole window the height of the screen part, and Full screen", () => {
    const { p, wrap, full, post } = page();
    p.say({ want: 4000, at: 600, veil: true });
    expect(wrap.style.getPropertyValue("--cz-page-h")).toBe("");
    expect(post).toHaveBeenCalledWith({ fit: false });
    expect(full.hidden).toBe(false);
    expect(wrap.classList.contains("cz-measuring")).toBe(false);
    p.say({ want: 4000, at: 600, veil: true });
    expect(wrap.style.getPropertyValue("--cz-page-h")).toBe("");
  });

  it("scrolls to the place of a link the reader tapped in the page, by itself or through the host's scroller", () => {
    const own = page();
    own.args.frame.getBoundingClientRect = () => ({ height: 600, top: 120 }) as DOMRect;
    const scrollBy = vi.spyOn(window, "scrollBy").mockImplementation(() => undefined);
    own.p.say({ to: 2500 });
    expect(scrollBy).toHaveBeenCalledWith({ top: 2612, behavior: "instant" });
    // No height comes of it, and nothing that is no number moves the post.
    expect(own.wrap.style.getPropertyValue("--cz-page-h")).toBe("");
    own.p.say({ to: "2500" });
    own.p.say({ to: Infinity });
    expect(scrollBy).toHaveBeenCalledTimes(1);
    scrollBy.mockRestore();

    const by = vi.fn();
    const phone = page(undefined, { top: () => 300, by });
    phone.args.frame.getBoundingClientRect = () => ({ height: 600, top: 1000 }) as DOMRect;
    phone.p.say({ to: 9e9 });
    expect(by).toHaveBeenCalledWith(1000 + 50_000 - 8 - 300);
  });

  it("sends the frame nothing but the style, whether it may scroll, and its height", () => {
    const { p, post, button } = page();
    p.say({ want: 900, at: 600, own: true, wide: true });
    button("My theme").click();
    p.full(true);
    p.full(false);
    for (const [message] of post.mock.calls) {
      const keys = Object.keys(message);
      expect(keys).toHaveLength(1);
      expect(["css", "fit", "at"]).toContain(keys[0]);
    }
    for (const [message] of post.mock.calls) {
      const { css } = message as { css?: string };
      if (css !== undefined) expect(css).not.toMatch(/https?:|localStorage|cookie/);
    }
  });

  it("makes nothing of a report that is not one", () => {
    const { p, wrap, post } = page();
    for (const junk of [null, 5, "x", [], { want: "<b>", at: {} }, { want: NaN, at: 600 }, { want: 900, at: Infinity }]) p.say(junk);
    expect(wrap.style.getPropertyValue("--cz-page-h")).toBe("");
    expect(post).not.toHaveBeenCalled();
  });

  it("hands on a new look when the theme around it changes, and stops when the post is closed", async () => {
    const { post, args, wrap } = page();
    wrap.style.setProperty("--_bg", "rgb(1, 2, 3)");
    document.documentElement.setAttribute("data-mode", "dark");
    await new Promise((r) => setTimeout(r, 0));
    const sent = post.mock.calls.filter(([m]) => "css" in m);
    args.cleanups.forEach((c) => c());
    document.documentElement.setAttribute("data-mode", "light");
    wrap.style.setProperty("--_bg", "rgb(9, 9, 9)");
    await new Promise((r) => setTimeout(r, 0));
    expect(post.mock.calls.filter(([m]) => "css" in m)).toHaveLength(sent.length);
    document.documentElement.removeAttribute("data-mode");
  });
});
