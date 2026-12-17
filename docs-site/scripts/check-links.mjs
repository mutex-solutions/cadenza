// Fails on a broken internal link: in the repository's docs/ Markdown (a
// missing file, heading or image), and, when the site is built, in every page
// under out/ (a link or asset under the base path that has no file).
//
//   node scripts/check-links.mjs                 # docs/, then out/ if it exists
//   node scripts/check-links.mjs --site <dir>    # only a built site, such as an unpacked cadenza-docs.tar.gz
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { anchors, external, htmlTargets, targets } from "./links.mjs";

const site = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const repo = resolve(site, "..");
const docs = join(repo, "docs");
const siteArg = process.argv.indexOf("--site");
const out = siteArg > 0 ? resolve(process.argv[siteArg + 1] ?? "") : join(site, "out");
// Keep in step with lib/shared.ts and next.config.mjs.
const basePath = "/cadenza/docs";

function walk(dir, ext) {
  const files = [];
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) files.push(...walk(p, ext));
    else if (p.endsWith(ext)) files.push(p);
  }
  return files;
}

const problems = [];
const anchorCache = new Map();
function anchorsOf(file) {
  if (!anchorCache.has(file)) anchorCache.set(file, anchors(readFileSync(file, "utf8")));
  return anchorCache.get(file);
}

// Every page under docs/ is either a site page (frontmatter with a title) or
// a stub that keeps an old link working ("This page moved").
const repoOnly = ["maintainers/", "hosted/", "release-notes/"];
const repoPages = new Set(["README.md", "cadenza.md"]);

// The repository's README links into docs/ too. --site checks only a built site.
for (const file of siteArg > 0 ? [] : [...walk(docs, ".md"), join(repo, "README.md")]) {
  const rel = file.startsWith(docs) ? relative(docs, file) : relative(repo, file);
  const text = readFileSync(file, "utf8");
  const sitePage = text.startsWith("---\ntitle: ");
  if (!sitePage && !repoOnly.some((p) => rel.startsWith(p)) && !repoPages.has(rel) && !text.includes("This page moved.")) {
    problems.push(`${rel}: no frontmatter title, and not a stub that says "This page moved."`);
  }
  for (const target of targets(text)) {
    if (external(target)) continue;
    const [path, hash] = target.split("#");
    const dest = path ? resolve(dirname(file), decodeURI(path)) : file;
    if (!existsSync(dest)) {
      problems.push(`${rel}: ${target}: no such file`);
      continue;
    }
    if (hash && dest.endsWith(".md") && !anchorsOf(dest).has(hash)) problems.push(`${rel}: ${target}: no heading for #${hash}`);
    if (sitePage && path && !dest.startsWith(docs) && !dest.endsWith(".md")) {
      problems.push(`${rel}: ${target}: a site page links a repository file; link it on GitHub instead`);
    }
  }
}

if (siteArg > 0 && !existsSync(out)) problems.push(`${out} does not exist`);
if (existsSync(out)) {
  let pages = 0;
  for (const file of walk(out, ".html")) {
    pages++;
    const html = readFileSync(file, "utf8");
    // A Markdown link the site didn't turn into a page address.
    for (const m of html.matchAll(/\shref="([^":]*\.md(?:#[^"]*)?)"/g))
      problems.push(`out/${relative(out, file)}: ${m[1]}: a .md link left unresolved`);
    for (const url of htmlTargets(html, basePath)) {
      const path = decodeURI(url.split(/[?#]/)[0]).slice(basePath.length);
      const dest = join(out, path);
      const found = existsSync(dest) && (statSync(dest).isFile() || existsSync(join(dest, "index.html")));
      if (!found && !existsSync(`${dest}.html`)) problems.push(`out/${relative(out, file)}: ${url}: nothing in out/ serves it`);
    }
  }
  if (pages === 0) problems.push(`${out} has no pages: run pnpm build`);
  if (!existsSync(join(out, "index.html"))) problems.push(`${out} has no index.html`);
  else console.log(`checked ${pages} built pages`);
}

if (problems.length) {
  console.error(problems.join("\n"));
  console.error(`\n${problems.length} broken link(s)`);
  process.exit(1);
}
console.log("no broken internal links");
