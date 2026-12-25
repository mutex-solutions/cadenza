// Builds the editor twice and checks both:
//   dist/web/                    the test page, cut into files as the web app will cut it; none may pass the
//                                web app's limit for a later chunk (client/size-budgets.json)
//   dist/phone/note-editor.html  one page with everything inside, for the phone's WebView: it needs no network
import { build } from "esbuild";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { brotliCompressSync, constants } from "node:zlib";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const dist = join(root, "dist");
const KB = 1024;
const budgets = JSON.parse(readFileSync(join(root, "../../size-budgets.json"), "utf8"));
const brotli = (data) =>
  brotliCompressSync(data, {
    params: { [constants.BROTLI_PARAM_QUALITY]: constants.BROTLI_MAX_QUALITY, [constants.BROTLI_PARAM_SIZE_HINT]: data.length },
  }).length;
const kb = (n) => `${(n / KB).toFixed(1)} KB`;

rmSync(dist, { recursive: true, force: true });
execFileSync("vite", ["build", "--logLevel", "warn"], { cwd: root, stdio: "inherit" });

let failed = false;
const sizes = {};
for (const name of readdirSync(join(dist, "web/assets")).sort()) {
  const data = readFileSync(join(dist, "web/assets", name));
  sizes[name] = { raw: data.length, brotli: brotli(data) };
  console.log(`${name.padEnd(34)} ${kb(data.length).padStart(10)}  brotli ${kb(sizes[name].brotli)}`);
  if (name.endsWith(".js") && sizes[name].brotli > budgets.web.laterChunkKB * KB) {
    console.error(`${name} is ${kb(sizes[name].brotli)} after Brotli; a later chunk may be ${budgets.web.laterChunkKB} KB.`);
    failed = true;
  }
}

// A file that imports the file that imports it starts with half of its parts missing: a package that is in
// no group of src/chunks.ts ends up like that.
const imports = (name) => [...readFileSync(join(dist, "web/assets", name), "utf8").matchAll(/from"\.\/([^"]+\.js)"/g)].map((m) => m[1]);
const reaches = (from, to, seen = new Set()) =>
  imports(from).some((next) => next === to || (!seen.has(next) && reaches(next, to, seen.add(next))));
for (const name of Object.keys(sizes).filter((n) => n.endsWith(".js"))) {
  if (reaches(name, name)) {
    console.error(`${name} imports itself through other files. Put every package it holds into a group of src/chunks.ts.`);
    failed = true;
  }
}

// The phone page: one script, one stylesheet, and a policy that lets the page load nothing else.
const { themeCss } = await import("@cadenza/tokens");
const bundle = await build({
  entryPoints: [join(root, "src/phone/main.ts")],
  bundle: true,
  minify: true,
  format: "iife",
  target: "es2020",
  platform: "browser",
  legalComments: "none",
  logLevel: "warning",
  write: false,
});
// "</script" inside the code would end the script element early.
const script = bundle.outputFiles[0].text.replace(/<\/(script)/gi, "<\\/$1");
const hash = createHash("sha256").update(script).digest("base64");
const html = readFileSync(join(root, "src/phone/page.html"), "utf8")
  .replace("__SCRIPT_HASH__", hash)
  .replace("__THEME_CSS__", () => themeCss())
  .replace("__SCRIPT__", () => script);
mkdirSync(join(dist, "phone"), { recursive: true });
writeFileSync(join(dist, "phone/note-editor.html"), html);
sizes["phone/note-editor.html"] = { raw: html.length, brotli: brotli(Buffer.from(html)) };
console.log(`${"phone/note-editor.html".padEnd(34)} ${kb(html.length).padStart(10)}  brotli ${kb(sizes["phone/note-editor.html"].brotli)}`);
writeFileSync(join(dist, "sizes.json"), JSON.stringify(sizes, null, 2));
if (failed) process.exit(1);
