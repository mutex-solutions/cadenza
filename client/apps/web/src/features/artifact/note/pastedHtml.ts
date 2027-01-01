// The words of HTML that another program copied, as a note's Markdown. It is read as data in a template: nothing of it
// enters the page, and no address in it is loaded. Every step here takes time by the length of what was copied.
const MAX_ROWS = 30;
const MAX_COLUMNS = 8;
const ADDRESS = /(?:https?:\/\/|www\.|mailto:)(?:[^\s<>"()[\]]|\([^\s<>"()[\]]*\))+/gi;
const BARE_ADDRESS = /^[^\s@/:]+(?:@[^\s@/:]+\.[a-z]{2,}|\.[a-z]{2,}\/\S+)$/i;
const NOT_SHOWN = /(?:^|;)\s*(?:display\s*:\s*none|visibility\s*:\s*(?:hidden|collapse))/i;
const NO_WORDS = "script, style, title, noscript";

export const firstLine = (words: string): string => words.split("\n", 1).join("");

/** An address a note keeps, ready to stand in a Markdown link; "" for any other. */
function webOrMail(raw: string): string {
  if (!/^\s*(https?:\/\/|mailto:)\S/i.test(raw)) return "";
  try {
    return new URL(raw).href.replace(/[()\\]/g, (c) => ({ "(": "%28", ")": "%29" })[c] ?? "%5C");
  } catch {
    return "";
  }
}

/** An address without the marks that end a sentence, or a shortened one. */
const ended = (address: string): string => /^.*[^.,;:!?'…]/.exec(address)?.[0] ?? "";

const linkOf = (el: Element): string => webOrMail(el.getAttribute("href") ?? "");

/** Whether the words are an address themselves, and not the beginning of the one they lead to. */
function saysOther(label: string, to: string): boolean {
  const words = label.slice(0, 5000);
  const said = words.match(ADDRESS)?.[0] ?? (BARE_ADDRESS.test(words) ? words : "");
  if (!said) return false;
  const scheme = /^(https?|mailto):/i.test(said) ? "" : /^[^/]+@/.test(said) ? "mailto:" : "https://";
  // A mail address is the same in capitals.
  const start = (address: string) => (/^mailto:/i.test(address) ? address.toLowerCase() : address.replace(/^https?:\/\/(www\.)?/, ""));
  const shown = start(webOrMail(scheme + ended(said)));
  return !shown || !`${start(to)}/`.startsWith(shown);
}

/** The first line of the words as a link, or with the address behind it where it names another one itself. */
function linked(words: string, to: string): string {
  const start = words.length - words.trimStart().length;
  const label = firstLine(words.slice(start)).trimEnd();
  if (!label) return words;
  const link = saysOther(label, to) ? `${label} (${to})` : `[${label.replace(/[[\]\\]/g, "\\$&")}](${to})`;
  return words.slice(0, start) + link + words.slice(start + label.length);
}

/**
 * Takes the address from links in code and in other links, and out of what the page didn't show.
 * besidePlain: the plain words are there too, and don't have the hidden ones.
 */
export function onlyShown(root: DocumentFragment, besidePlain: boolean): void {
  root.querySelectorAll("pre a, code a, a a").forEach((a) => a.removeAttribute("href"));
  let last: Element | undefined;
  for (const el of root.querySelectorAll("[hidden], [aria-hidden='true'], [style]")) {
    const gone = el.hasAttribute("hidden") || NOT_SHOWN.test(el.getAttribute("style") ?? "");
    if (last?.contains(el) || !(gone || el.getAttribute("aria-hidden") === "true")) continue;
    last = el;
    if (gone && besidePlain) el.remove();
    for (const a of [el, ...el.querySelectorAll("a")]) a.removeAttribute("href");
  }
}

/** A small table as Markdown, a larger one with a tab between its cells; undefined when it only lays out a page. */
function tableText(table: HTMLTableElement, markdown: boolean): string | undefined {
  // Asked first: tables in tables would be read again for each one around them.
  if (table.querySelector("table")) return undefined;
  const inLine = (cell: Element) => read(cell, markdown).replace(/\s+/g, (blank) => (/[\t\n]/.test(blank) ? " " : blank));
  const rows = [...table.rows].map((row) =>
    [...row.cells].flatMap((c) => [inLine(c), ...Array<string>(Math.min(c.colSpan, 100) - 1).fill("")]),
  );
  const width = rows.reduce((most, r) => Math.max(most, r.length), 0);
  if (width < 2) return undefined;
  if (!markdown || rows.length > MAX_ROWS || width > MAX_COLUMNS || table.querySelector("[rowspan]:not([rowspan='1'])")) {
    return rows.map((r) => r.join("\t")).join("\n");
  }
  const line = (cells: string[]) => `| ${cells.join(" | ")} |`;
  const [head, ...rest] = rows.map((r) => line(Array.from({ length: width }, (_, i) => (r[i] ?? "").replaceAll("|", "\\|"))));
  return [head, line(Array<string>(width).fill("---")), ...rest].join("\n");
}

/** The words of HTML that came without any plain ones. markdown: with its links and tables. */
export function read(root: Node, markdown = false): string {
  const parts: string[] = [];
  let gap = 0;
  const put = (text: string, around = 0) => {
    parts.push("\n".repeat(around || gap), text);
    gap = around;
  };
  function node(n: Node): void {
    if (n.nodeType === Node.TEXT_NODE) {
      const text = n.textContent ?? "";
      if (!gap || text.trim()) put(text);
      return;
    }
    const tag = n.nodeName.toLowerCase();
    if (n instanceof Element && n.matches(NO_WORDS)) return;
    if (tag === "br") return void parts.push("\n");
    if (tag === "a" && markdown) {
      const to = linkOf(n as Element);
      const words = to && read(n);
      if (words) {
        const all = n.textContent ?? "";
        return put(all.slice(0, all.length - all.trimStart().length) + linked(words, to) + all.slice(all.trimEnd().length));
      }
    }
    if (tag === "table") {
      const text = tableText(n as HTMLTableElement, markdown);
      if (text !== undefined) return put(text, 2);
    }
    const lines = tag === "p" ? 2 : /^(div|li|tr|h[1-6]|blockquote|pre|section|article)$/.test(tag) ? 1 : 0;
    gap = Math.max(gap, lines);
    n.childNodes.forEach(node);
    gap = Math.max(gap, lines);
  }
  node(root);
  return parts.join("").trim();
}

/** Letters alone, all small where that keeps their number: a page may show its words in capitals. */
function letters(text: string): string {
  const small = text.toLowerCase();
  return (small.length === text.length ? small : text).replace(/\s/g, "");
}

/**
 * The plain words exactly as they are, with the links the HTML has among them. Each piece of the HTML is
 * looked for behind the one before it, so a link lands on its own words. from: nothing goes in before this place.
 */
export function withLinks(plain: string, root: Node, from: number): string {
  const all = letters(plain);
  /** Where each letter of `all` is in the plain words. */
  const at = Array.from(plain.matchAll(/\S/g), (m) => m.index);
  /** The addresses the plain words say themselves, as Markdown and a copied address do. */
  const bare = (to: string) => to.replace(/\/$/, "");
  const said = new Set(Array.from(plain.matchAll(ADDRESS), ([a]) => bare(webOrMail(ended(a)))));
  const out: string[] = [];
  let end = 0;
  let done = 0;
  /** Where these words are, not far from the last ones: a list's signs may stand between. */
  const find = (words: string): [number, number] | undefined => {
    const wanted = letters(words);
    const near = all.slice(done, done + wanted.length * 9);
    let i = -1;
    let tries = 50;
    // Looking for all the words at once could compare all of them at every place, in a text that repeats itself.
    do i = near.indexOf(wanted.slice(0, 50), i + 1);
    while (i >= 0 && !near.startsWith(wanted, i) && --tries);
    if (!wanted || i < 0 || !tries) return undefined;
    done += i + wanted.length;
    return [at[done - wanted.length] ?? 0, (at[done - 1] ?? 0) + 1];
  };
  const walk = (n: Node): void => {
    if (n.nodeType === Node.TEXT_NODE) return void find(n.textContent ?? "");
    if (n instanceof Element) {
      if (n.matches(NO_WORDS)) return;
      const to = n.matches("a") ? linkOf(n) : "";
      const found = to && !said.has(bare(to)) && find(n.textContent ?? "");
      if (found) {
        if (found[0] >= from) {
          out.push(plain.slice(end, found[0]), linked(plain.slice(...found), to));
          end = found[1];
        }
        return;
      }
    }
    n.childNodes.forEach(walk);
  };
  walk(root);
  return out.join("") + plain.slice(end);
}
