// The rules the link checker applies, kept apart from the file walking so
// they can be tested on strings.

/** Heading anchors as GitHub and Fumadocs make them (github-slugger). */
export function slug(text, seen = new Map()) {
  const base = text
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\p{M}\s_-]/gu, "")
    .replace(/\s/g, "-");
  const n = seen.get(base) ?? 0;
  seen.set(base, n + 1);
  return n === 0 ? base : `${base}-${n}`;
}

/** Markdown with fenced code blocks and inline code removed: links there are examples. */
export function prose(markdown) {
  return markdown.replace(/^(```|~~~)[^\n]*\n[\s\S]*?^\1[^\n]*$/gm, "").replace(/`[^`\n]*`/g, "");
}

/** The anchors a Markdown page defines: one per heading outside code. */
export function anchors(markdown) {
  const seen = new Map();
  const out = new Set();
  for (const m of prose(markdown).matchAll(/^#{1,6}\s+(.+?)\s*#*\s*$/gm)) {
    out.add(slug(m[1].replace(/\[([^\]]*)\]\([^)]*\)/g, "$1").replace(/[*_]/g, ""), seen));
  }
  return out;
}

/** Every link and image target in a Markdown page, outside code. */
export function targets(markdown) {
  const out = [];
  for (const m of prose(markdown).matchAll(/!?\[(?:[^\]]|\][^(])*?\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g)) out.push(m[1]);
  return out;
}

/** Whether a link leaves the repository (a web address, mail, a phone app's scheme). */
export function external(target) {
  return /^[a-z][a-z0-9+.-]*:/i.test(target);
}

/** Internal links in built HTML: href and src values under the site's base path. */
export function htmlTargets(html, basePath) {
  const out = [];
  for (const m of html.matchAll(/\s(?:href|src)="([^"]+)"/g)) {
    const url = m[1].replace(/&amp;/g, "&");
    if (url === basePath || url.startsWith(`${basePath}/`)) out.push(url);
  }
  return out;
}
