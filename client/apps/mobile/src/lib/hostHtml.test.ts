import { describe, expect, it } from "vitest";
import { EMPTY_PAGE, FRAMES_SCRIPT } from "./hostFrames";
import { buildHostHtml, hostStyles } from "./hostHtml";
import { hostCsp } from "./hostPolicy";

describe("buildHostHtml", () => {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "dark", key: "k3y", nonce: "n1" });

  const page = { serverUrl: "https://cz.example.com", nonce: "n1" };

  it("sets the policy before everything but the helper that opens web pages", () => {
    const head = html.slice(html.indexOf("<head>") + 6).trimStart();
    const helper = `<script>${FRAMES_SCRIPT}</script>`;
    expect(head.startsWith(helper)).toBe(true);
    expect(
      head
        .slice(helper.length)
        .trimStart()
        .startsWith(`<meta http-equiv="Content-Security-Policy" content="${hostCsp(page)}">`),
    ).toBe(true);
  });

  it("gives web pages the same policy and the same empty document as the web app", () => {
    const read = import.meta.glob(["../../../../packages/viewer/src/sandbox.ts"], { query: "?raw", import: "default", eager: true });
    const policy = /WEBPAGE_CSP =\s*"([^"]+)"/.exec(Object.values(read)[0] ?? "")?.[1];
    expect(policy).toMatch(/^default-src 'none'/);
    expect(FRAMES_SCRIPT).toContain(JSON.stringify(policy));
    for (const line of ['"cz-page-ready"', "document.write("]) expect(decodeURIComponent(EMPTY_PAGE)).toContain(line);
    expect(FRAMES_SCRIPT).toContain(`"${EMPTY_PAGE}"`);
    // It is the address as a WebView names it: nothing in it is written another way there.
    expect(new URL(EMPTY_PAGE).href).toBe(EMPTY_PAGE);
    expect(EMPTY_PAGE).toMatch(/^data:text\/html;charset=utf-8,[\w.~%-]+$/);
  });

  it("runs its own scripts and the server's viewer files only, and reaches nothing it doesn't need", () => {
    const rules = Object.fromEntries(
      hostCsp(page)
        .split("; ")
        .map((rule) => [rule.split(" ")[0], rule.split(" ").slice(1).join(" ")]),
    );
    expect(rules).toEqual({
      "default-src": "'none'",
      "script-src": "'nonce-n1' https://cz.example.com/viewer/",
      "style-src": "'unsafe-inline'",
      "img-src": "'self' data: blob:",
      "media-src": "'self' data: blob:",
      "font-src": "data:",
      "connect-src": "'self' data:",
      "frame-src": "data:",
      "base-uri": "'none'",
      "form-action": "'none'",
    });
    // Each script of the page's own carries the nonce, and so does the one the page adds. One the server serves has none:
    // with it the policy would let the script come from wherever the server's answer sends the page.
    const after = html.slice(html.indexOf(hostCsp(page)));
    expect(after.match(/<script(?! nonce="n1")[^>]*>/g)).toEqual(['<script src="/viewer/viewer.js">']);
    expect(after).not.toMatch(/<script nonce="n1"[^>]* src=/);
    expect(after.match(/createElement\("script"\);\s+s\.nonce = NONCE;/g)).toHaveLength(1);
    expect(after).toMatch(/createElement\("script"\);\s+s\.src = "\/viewer\/" \+ file/);
  });

  it("lets pictures and video load from where the server's files are too", () => {
    const page = buildHostHtml({
      serverUrl: "https://cz.example.com",
      theme: "dark",
      key: "k",
      nonce: "n1",
      fileOrigins: ["https://files.example"],
    });
    expect(page).toContain("img-src 'self' data: blob: https://files.example;");
    expect(page).toContain("media-src 'self' data: blob: https://files.example;");
    expect(page).toContain("connect-src 'self' data: https://files.example;");
  });

  it("loads the part that draws a page in the post", () => {
    expect(html).toContain('inpage: function () { return part("inpage"); }');
  });

  it("loads the viewer from the server and defines the bridge", () => {
    expect(html).toContain('<script src="/viewer/viewer.js"></script>');
    expect(html.indexOf("/viewer/viewer.js")).toBeLessThan(html.indexOf("window.__cz ="));
    expect(html).toContain('send({ type: "ready" })');
    expect(html).toContain('var KEY = "k3y";');
    expect(html).toContain("m.k = KEY;");
    expect(html).toContain('<meta name="referrer" content="no-referrer">');
  });

  it("runs the viewer the phone kept instead of asking the server, so an artifact reads with no connection", () => {
    const js = 'var CadenzaViewer={close:"</script><b>",amp:"a&b"};';
    const kept = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "dark", key: "k", nonce: "n1", viewerJs: js });
    expect(kept).not.toContain('src="/viewer/viewer.js"');
    expect(kept).not.toContain("</script><b>");
    const text = /s\.text=(".*?");document\.head/.exec(kept)?.[1];
    expect(JSON.parse(text ?? "null")).toBe(js);
    expect(kept.indexOf("s.text=")).toBeLessThan(kept.indexOf("window.__cz ="));
  });

  it("fetches a canvas's own images (cadenza-file:<sha256>) through the bridge, like attachments", () => {
    expect(html).toContain(`img[data-file]`);
    expect(html).toContain(`child.removeAttribute("src")`);
    expect(html).toContain("opts.resolveFile(sha)");
    expect(html).toContain(".cz-host-summary img{max-width:100%");
  });
  it("never contains a token, and names the server only as the place of the viewer", () => {
    expect(html).not.toMatch(/token|Bearer|Authorization/i);
    expect(html.match(/[^ ]*cz\.example\.com[^ ;]*/g)).toEqual(["https://cz.example.com/viewer/"]);
  });

  it("applies the theme", () => {
    expect(html).toContain('data-theme="dark"');
    expect(buildHostHtml({ serverUrl: "https://c.test", theme: "light", key: "k", nonce: "n1" })).toContain("color-scheme:light");
  });
});

describe("hostStyles", () => {
  const c = {
    a1: "#F0A35E",
    a2: "#59C48B",
    a3: "#7DA7FF",
    bg: "#09090B",
    surface: "#1E1E21",
    line: "#2F2F33",
    text: "#E9E9EE",
    text2: "#A6A6B0",
    muted: "#7E7E89",
    edge: "#6E6E77",
    mutedOnFill: "#B3B3BC",
    accent: "#A594FF",
    good: "#59C48B",
    bad: "#F2766E",
    warn: "#E3A84E",
  };
  it("hands charts and diagrams the theme's three extra colours", () => {
    expect(hostStyles(c, "dark")).toContain("--cz-a1:#F0A35E;--cz-a2:#59C48B;--cz-a3:#7DA7FF;");
  });
  it("paints the page in the app's own colours, never the viewer's navy defaults (UP-7)", () => {
    const css = hostStyles(c, "dark");
    expect(css).toContain("background:#09090B");
    expect(css).toContain("--cz-bg:#09090B");
    expect(css).toContain("--cz-surface:#1E1E21");
    expect(css).not.toMatch(/0b0f14|0f141b/i);
  });
  it("draws the quiet text of a question on its tinted card in the stronger colour", () => {
    const css = hostStyles(c, "dark");
    expect(css).toContain("--cz-muted-on-fill:#B3B3BC");
    expect(css).toContain("#posts .cz-q{--cz-muted:var(--cz-muted-on-fill);");
  });
  it("draws an edge you can see around the box for your own words", () => {
    expect(hostStyles(c, "dark")).toMatch(/#posts \.cz-q-words\{[^}]*border:1px solid var\(--cz-edge\)/);
  });
  it("leaves picking instructions and Cancel to the native reader", () => {
    expect(hostStyles(c, "dark")).toContain("#posts .cz-pickbar{display:none}");
  });
  it("letters each block ([A] Summary) and reads at 17/27", () => {
    const css = hostStyles(c, "dark");
    expect(css).toContain("counter(blk,upper-alpha)");
    // The counter only stands in for the letter an older viewer doesn't write.
    expect(css.indexOf('h3[data-post-letter]::before{content:"[" attr(data-post-letter) "]"')).toBeGreaterThan(css.indexOf("counter(blk"));
    // The letter is for the eye: a screen reader would say "[]" before each heading.
    expect(css).toContain('"]" / ""');
    expect(css).toContain("17px/27px");
  });
  it("is used by the page, and the page no longer repeats each post's title", () => {
    const html = buildHostHtml({ serverUrl: "https://c.test", theme: "dark", key: "k", nonce: "n1", colors: c });
    expect(html).toContain("--cz-accent:#A594FF");
    expect(html).not.toContain('document.createElement("h2")');
    expect(html).toContain('type: "height"');
  });
  it("reads in the chosen font and at the chosen Text size (selfhost QA F10)", () => {
    const css = hostStyles(c, "dark", { scale: 1.125, sans: "IBM Plex Sans", mono: "IBM Plex Mono" });
    expect(css).toContain('font:19.1px/30.4px "IBM Plex Sans",system-ui');
    expect(css).toContain('--cz-mono:"IBM Plex Mono",ui-monospace');
    expect(css).toContain(".cz-md{font-size:19.1px;line-height:30.4px}");
    // What the viewer draws, too: tables, code, numbers.
    expect(css).toContain("--cz-u:1.1px;");
    // The headings of a template's parts too, like the screen around them, and they grow with the text.
    expect(css).toContain('h3{font:600 16.9px/27px "IBM Plex Mono",ui-monospace');
    expect(hostStyles(c, "dark", { scale: 0.875, sans: 'x";}body{', mono: "" })).toContain('font:14.9px/23.6px "xbody",system-ui');
  });
});
