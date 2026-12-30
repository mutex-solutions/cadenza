// The page for Keys for agents is the app's page with the hash of every script and style in it, so that the browser runs
// only the files of this very build. The server sends it under its addresses with a policy of its own
// (internal/adapters/webapp/keyspage.go).
import { createHash } from "node:crypto";
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

/**
 * A style's address on this page, which no other page has: Firefox takes a style that another page of the tab loaded from
 * its memory, without a look at the hash. Scripts are always compared, by every browser.
 */
const OWN = "?keys";

const hashOf = (bytes) => `sha256-${createHash("sha256").update(bytes).digest("base64")}`;

/** Changes html once, or fails: a page without its hashes must not be built. */
function change(html, from, to) {
  const changed = html.replace(from, to);
  if (changed === html) throw new Error(`keys-page: index.html has no ${from}`);
  return changed;
}

/** dir: the finished build. */
function keysPageOf(dir) {
  const hash = (path) => hashOf(readFileSync(join(dir, path)));
  const integrity = {};
  for (const file of readdirSync(join(dir, "assets")).sort())
    if (/\.(js|css)$/.test(file)) integrity[`/assets/${file}`] = hash(`assets/${file}`);
  let html = readFileSync(join(dir, "index.html"), "utf8");
  // start.js asks early for what the library shows. This page has no library.
  html = change(html, /\s*<!--[^>]*-->\s*<script src="\/config\.js"><\/script>\s*<script src="\/start\.js"><\/script>/, () => {
    // The names of later files stand only in code, so their hashes are a list: the browser reads those of scripts itself,
    // and the loader below those of styles.
    const list = `<script type="importmap">${JSON.stringify({ integrity })}</script>`;
    const config = `<script src="/config.js" integrity="${hash("config.js")}"></script>`;
    return `\n    <meta name="cadenza-page" content="keys" />\n    ${list}\n    ${config}`;
  });
  return html.replace(/<(?:script type="module"|link rel="(?:modulepreload|stylesheet)")[^>]*? (?:src|href)="([^"]+)"/g, (tag, path) => {
    if (!integrity[path]) throw new Error(`keys-page: no hash of ${path}`);
    const own = path.endsWith(".css") ? tag.replace(`"${path}"`, `"${path}${OWN}"`) : tag;
    return `${own} integrity="${integrity[path]}"`;
  });
}

const FOUND = "const isCss = isCssPreloadUrl(dep);";
/** Elsewhere there is no list. */
const HASH =
  'const hash = (window.cadenzaHashes ??= JSON.parse(document.querySelector("script[type=importmap]")?.text || "{}").integrity || {})[dep.pathname] || "";' +
  `if (isCss && hash) dep.search = "${OWN}";`;
const HREF = "link.href = dep.href;";
/** Before the address, for the browser asks for the file with what it knows by then. */
const INTEGRITY = "link.integrity = hash;";

/** @returns {import("vite").Plugin} */
export function keysPage() {
  return {
    name: "keys-page",
    apply: "build",
    transform: {
      filter: { id: /vite\/preload-helper/ },
      handler: (code) =>
        code.includes(FOUND) && code.includes(HREF) ? code.replace(FOUND, FOUND + HASH).replace(HREF, INTEGRITY + HREF) : undefined,
    },
    writeBundle({ dir }, bundle) {
      const loader = Object.values(bundle).find((f) => f.type === "chunk" && f.code.includes("vite:preloadError"));
      if (!loader?.code.includes("script[type=importmap]") || !loader.code.includes(OWN))
        throw new Error("keys-page: Vite loads later files another way now");
      if (existsSync(join(dir, "index.html"))) writeFileSync(join(dir, "keys-page.html"), keysPageOf(dir));
    },
  };
}
