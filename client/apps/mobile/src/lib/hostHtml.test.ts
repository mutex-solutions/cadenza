import { describe, expect, it } from "vitest";
import { buildHostHtml, hostCsp, hostStyles } from "./hostHtml";

describe("buildHostHtml", () => {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "dark", key: "k3y" });

  it("puts the CSP meta first in head", () => {
    const head = html.slice(html.indexOf("<head>") + 6).trimStart();
    expect(head.startsWith('<meta http-equiv="Content-Security-Policy"')).toBe(true);
    expect(html).toContain(hostCsp());
  });

  it("CSP blocks everything by default and allows only what agent pages and the viewer need", () => {
    const csp = hostCsp();
    expect(csp).toMatch(/^default-src 'none'/);
    expect(csp).toContain("script-src 'self' 'unsafe-inline'");
    expect(csp).not.toMatch(/nonce-|unsafe-eval/);
    expect(csp).toContain("img-src 'self' data: blob:;");
    expect(csp).toContain("media-src 'self' data: blob:;");
    expect(csp).toContain("base-uri 'none'");
    expect(csp).toContain("form-action 'none'");
  });

  it("lets pictures and video load from where the server's files are too", () => {
    const page = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "dark", key: "k", fileOrigins: ["https://files.example"] });
    expect(page).toContain("img-src 'self' data: blob: https://files.example;");
    expect(page).toContain("media-src 'self' data: blob: https://files.example;");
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
    const kept = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "dark", key: "k", viewerJs: js });
    expect(kept).not.toContain('src="/viewer/viewer.js"');
    expect(kept).not.toContain("</script><b>");
    const text = /s\.text=(".*?");document\.head/.exec(kept)?.[1];
    expect(JSON.parse(text ?? "null")).toBe(js);
    expect(kept.indexOf("s.text=")).toBeLessThan(kept.indexOf("window.__cz ="));
  });

  it("lets the viewer read a kept page or text file, which comes as a data: link", () => {
    expect(hostCsp()).toContain("connect-src 'self' https: data:");
  });

  it("fetches a canvas's own images (cadenza-file:<sha256>) through the bridge, like attachments", () => {
    expect(html).toContain(`img[data-file]`);
    expect(html).toContain(`child.removeAttribute("src")`);
    expect(html).toContain("opts.resolveFile(sha)");
    expect(html).toContain(".cz-host-summary img{max-width:100%");
  });
  it("never contains a token or the server URL in the page", () => {
    expect(html).not.toMatch(/token|Bearer|Authorization/i);
    expect(html).not.toContain("cz.example.com");
  });

  it("applies the theme", () => {
    expect(html).toContain('data-theme="dark"');
    expect(buildHostHtml({ serverUrl: "x", theme: "light", key: "k" })).toContain("color-scheme:light");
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
    // The letter is for the eye: a screen reader would say "[]" before each heading.
    expect(css).toContain('"]" / ""');
    expect(css).toContain("17px/27px");
  });
  it("is used by the page, and the page no longer repeats each post's title", () => {
    const html = buildHostHtml({ serverUrl: "https://c.test", theme: "dark", key: "k", colors: c });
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
