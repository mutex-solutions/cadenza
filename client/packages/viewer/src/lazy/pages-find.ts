/** Find in a paged post: every page's title and every part's heading and text as it reads on screen, folded or not. */
import { searchName, type PageEntry } from "@cadenza/app-state";
import { seenLetters } from "@cadenza/app-transport";

interface IndexedPart {
  name: string;
  heading: string;
  text: string;
  low: string;
}

/** What Find looks through for one page. */
export interface PageIndex {
  page: PageEntry;
  low: string;
  parts: IndexedPart[];
}

/** A part that holds the words, with the text around the first of them. */
interface FoundPart {
  name: string;
  heading: string;
  excerpt: string;
}

/** A page Contents lists: every page without words to find, else those that hold them. */
export interface Found {
  page: PageEntry;
  parts: FoundPart[];
}

// Not the reader's text: a chart's source, status lines, pins.
const SKIP = ".cz-source,.cz-note,.cz-loading,.cz-marker,.cz-comment,.cz-visually-hidden,script,style,iframe";

/** The text of a part as it reads, in one line. */
function readable(el: Element): string {
  let out = "";
  for (const n of Array.from(el.childNodes)) {
    if (n.nodeType === 3) out += n.nodeValue ?? "";
    else if (n.nodeType === 1 && !(n as Element).matches(SKIP)) out += ` ${readable(n as Element)} `;
  }
  return out.replace(/\s+/g, " ").trim().normalize("NFC");
}

/** Reads what Find looks through from the drawn parts. */
export function indexPages(pages: readonly PageEntry[], slot: (name: string) => HTMLElement | undefined): PageIndex[] {
  return pages.map((page) => ({
    page,
    low: searchName(page.title),
    parts: page.parts.flatMap((name) => {
      const el = slot(name);
      if (!el) return [];
      const heading = readable(el.querySelector(":scope > h3") ?? el.ownerDocument.createElement("i"));
      const text = Array.from(el.children)
        .filter((c) => c.tagName !== "H3" && !c.matches(SKIP))
        .map(readable)
        .join(" ");
      return [{ name, heading, text, low: searchName(`${heading} ${text}`) }];
    }),
  }));
}

const BEFORE = 40;
const AFTER = 90;

function excerpt(text: string, words: string[]): string {
  const forms = searchName(text).split("\n");
  const found = Math.min(...forms.flatMap((low) => words.map((w) => low.indexOf(w))).filter((i) => i >= 0), Infinity);
  const at = Number.isFinite(found) ? found : BEFORE;
  // It starts and ends with whole characters.
  let [from, to, end] = [0, 0, 0];
  for (const { length } of seenLetters(text)) {
    if (end < at - BEFORE) from = end + length;
    end += length;
    if (end <= at + AFTER) to = end;
  }
  return (from > 0 ? "…" : "") + text.slice(from, to) + (to < text.length ? "…" : "");
}

/** The pages that hold every word of `query`, each with the parts that do; every page when there are no words. */
export function findInPages(index: readonly PageIndex[], query: string): Found[] {
  // As typed, not also without its accents: a word with accents finds only itself.
  const words = (searchName(query).split("\n")[0] ?? "").split(/\s+/).filter(Boolean);
  if (!words.length) return index.map((p) => ({ page: p.page, parts: [] }));
  return index.flatMap((p) => {
    const parts = p.parts
      .filter((part) => words.every((w) => part.low.includes(w) || p.low.includes(w)) && words.some((w) => part.low.includes(w)))
      .map((part) => ({ name: part.name, heading: part.heading, excerpt: excerpt(part.text, words) }));
    return parts.length || words.every((w) => p.low.includes(w)) ? [{ page: p.page, parts }] : [];
  });
}
