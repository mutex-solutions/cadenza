// @vitest-environment node
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, expect, it } from "vitest";
import { keysPage } from "./keys-page.mjs";

const HEAD = `<head>
    <!-- First: early. -->
    <script src="/config.js"></script>
    <script src="/start.js"></script>
    <link rel="icon" href="/icon.svg" />
    <script type="module" crossorigin src="/assets/index.js"></script>
    <link rel="modulepreload" crossorigin href="/assets/part.js">
    <link rel="stylesheet" crossorigin href="/assets/index.css">
</head>`;
const hashOf = (text) => `sha256-${createHash("sha256").update(text).digest("base64")}`;
const LOADER = { "app.js": { type: "chunk", code: 'vite:preloadError "script[type=importmap]" "?keys"' } };

let dir;
beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), "keys-page-"));
  mkdirSync(join(dir, "assets"));
  const files = { "config.js": "config", "index.html": HEAD, "assets/font.woff2": "font" };
  for (const name of ["index.js", "part.js", "Later.js", "index.css", "later.css"]) files[`assets/${name}`] = name;
  for (const [name, text] of Object.entries(files)) writeFileSync(join(dir, name), text);
});
afterEach(() => rmSync(dir, { recursive: true }));

it("names every script and style of the build with its hash, those loaded later in a list", () => {
  keysPage().writeBundle({ dir }, LOADER);
  const html = readFileSync(join(dir, "keys-page.html"), "utf8");
  const list = JSON.parse(/<script type="importmap">(.*)<\/script>/.exec(html)[1]).integrity;
  const names = ["Later.js", "index.css", "index.js", "later.css", "part.js"];
  expect(list).toEqual(Object.fromEntries(names.map((name) => [`/assets/${name}`, hashOf(name)])));
  for (const [path, text] of [
    ["/assets/index.js", "index.js"],
    ["/assets/part.js", "part.js"],
    // A style has an address no other page loads it from.
    ["/assets/index.css?keys", "index.css"],
  ])
    expect(html).toContain(`"${path}" integrity="${hashOf(text)}"`);
  expect(html).toContain(`<script src="/config.js" integrity="${hashOf("config")}">`);
  expect(html).toContain('<meta name="cadenza-page" content="keys" />');
  // The list has to stand before the first script that is a module.
  expect(html.indexOf("importmap")).toBeLessThan(html.indexOf('type="module"'));
  expect(html).not.toContain("start.js");
});

/** The address and hash of a later file as the changed lines of Vite's loader set them. */
function laterFile(file, integrity) {
  const lines = "const isCss = isCssPreloadUrl(dep);const link = {};link.href = dep.href;return link;";
  const code = keysPage().transform.handler(lines);
  const document = { querySelector: () => integrity && { text: JSON.stringify({ integrity }) } };
  const load = new Function("document", "window", "isCssPreloadUrl", "dep", code);
  const { href, integrity: hash } = load(document, {}, (url) => url.pathname.endsWith(".css"), new URL(file, "https://cz.test"));
  return [href.slice("https://cz.test".length), hash];
}

it("gives later files their hash, and a style an address of its own, on this page and no other", () => {
  const list = { "/assets/later.css": "sha256-1", "/assets/Later.js": "sha256-2" };
  expect(laterFile("/assets/later.css", list)).toEqual(["/assets/later.css?keys", "sha256-1"]);
  expect(laterFile("/assets/Later.js", list)).toEqual(["/assets/Later.js", "sha256-2"]);
  expect(laterFile("/assets/later.css")).toEqual(["/assets/later.css", ""]);
});

it("fails the build when a file has no hash, or later styles would be loaded without theirs", () => {
  for (const code of ["vite:preloadError", 'vite:preloadError "script[type=importmap]"'])
    expect(() => keysPage().writeBundle({ dir }, { "app.js": { type: "chunk", code } })).toThrow("another way");
  rmSync(join(dir, "assets/part.js"));
  expect(() => keysPage().writeBundle({ dir }, LOADER)).toThrow("no hash of /assets/part.js");
  writeFileSync(join(dir, "index.html"), "<head></head>");
  expect(() => keysPage().writeBundle({ dir }, LOADER)).toThrow("index.html has no");
});
