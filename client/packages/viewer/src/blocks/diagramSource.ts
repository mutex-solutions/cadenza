/**
 * Mermaid draws in the page, so a picture or a style in a diagram's source would load from its server before the
 * finished diagram is cleaned. These write every web address in the source so that no browser follows it: with a word
 * joiner inside, which nobody sees. The page's policy blocks other servers too; this holds where there is none.
 */
const JOINER = "\u2060";

/** What mermaid takes out before it draws, which can hide an address: settings, comments, and comments inside settings. */
const SETTINGS = /%%\{\s*\w(?:(?!\}%%)[^])*(?:\}%%)?/g;
const COMMENTS = /^[^\S\n]*%%(?!\{)[^\n]+\n?/gm;
const COMMENTS_IN_SETTINGS = /%%(?=\}%%)[^\n]*\n?/g;

/** One character of the source, maybe written as an escape: `&#104;`, `#104;`, `&#x68;`, `&colon;`, `\x68`, `\u0068`, `\68 `. */
const CHARACTER =
  /&?#x0*([\da-f]{1,6});?|&?#0*(\d{1,7});?|&?#?(colon|Tab|NewLine);|\\(?:x([\da-f]{2})|u([\da-f]{4})|U([\da-f]{8})|([\da-f]{1,6}) ?|([tnr])|\n +)|[^]/gi;
/** Two slashes of either kind, maybe escaped, with nothing between them that a browser keeps. */
const SLASH = String.raw`(?:&?#(?:0*(?:47|92)|x0*(?:2f|5c));?|&?#?b?sol;|\\(?:x|u00|U000000|0{0,4})(?:2f|5c) ?|[\\/])`;
const GAP = String.raw`(?:[\t\r\n]|&?#(?:0*(?:9|10|13)|x0*[9ad]);?|&?#?(?:Tab|NewLine);|\\(?:[tnr]|\n +|(?:x0|u000|0{0,4})[9ad] ?))*`;
const SLASHES = new RegExp(`${SLASH}(?=${GAP}${SLASH}(?! ))`, "gi");

/** A word, a closing bracket or an arrow, maybe with slashes. No address starts after one, but `HTTP:GET` and a formula's `\\\\` do. */
const AFTER_WORDS = /(?:[^\\#&\p{L}\p{M}\p{N}_][\p{L}\p{M}\p{N}_]+|\\(?![\da-f]+\s*$)[a-z]{3,}|[)\]}]|->{1,2}[+-]?)\s*[\\/]*$/iu;

function startsAddress(text: string, at: number): boolean {
  return !AFTER_WORDS.test((at > 200 ? "" : "\n") + text.slice(Math.max(0, at - 200), at));
}

function character(m: RegExpMatchArray): string {
  const [all, hex, dec, name, x, u, long, css] = m;
  if (name) return name.toLowerCase() === "colon" ? ":" : "\n";
  const code = dec === undefined ? parseInt(hex ?? x ?? u ?? long ?? css ?? "", 16) : Number(dec);
  return (code < 128 ? String.fromCharCode(code) : all).toLowerCase();
}

/** Where the colon of each `http:` or `https:` in the text is, and where its address starts. A space or a colon after it makes it a name. */
function* schemes(text: string): Generator<[colon: number, start: number]> {
  let start = 0;
  // Which of "h", "ht", "htt", "http" and "https" the characters before this one can be, as bits.
  let read = 0;
  for (const m of text.matchAll(CHARACTER)) {
    const c = character(m);
    if (c === ":" && read & 24 && !/[ :]/.test(text[m.index + m[0].length] ?? "")) yield [m.index, start];
    if (c === "h") [read, start] = [1, m.index];
    else if (m[8])
      read |= m[8].toLowerCase() === "t" ? (read & 3) << 1 : 0; // `\t` is a tab, or a t in a style
    else if (c === "t") read = (read & 3) << 1;
    else if (c === "p") read = (read & 4) << 1;
    else if (c === "s") read = (read & 8) << 1;
    else if (!/^(?:[\t\r\n\\]|\\\n +)$/.test(c)) read = 0;
  }
}

/** The text without what matches, and where each of its characters was in the source. */
function without(pattern: RegExp, text: string, was: number[]): [string, number[]] {
  let end = 0;
  let kept = "";
  const places: number[] = [];
  const keep = (to: number) => {
    kept += text.slice(end, to);
    for (let i = end; i < to; i++) places.push(was[i] ?? 0);
  };
  for (const m of text.matchAll(pattern)) {
    keep(m.index);
    end = m.index + m[0].length;
  }
  keep(text.length);
  return [kept, places];
}

/** The source with its web addresses broken, for mermaid only. Everything else stays as written. */
export function withoutAddresses(source: string): string {
  // A node's settings are YAML, where an address can follow a word.
  const yaml = /^[^\n@]*@[^\n]*\{/m.test(source);
  const breaks = new Set<number>();
  const written: [string, number[]] = [source, Array.from({ length: source.length }, (_, i) => i)];
  for (const [text, was] of [written, without(COMMENTS, ...without(SETTINGS, ...written)), without(COMMENTS_IN_SETTINGS, ...written)]) {
    for (const [colon, start] of schemes(text)) if (yaml || startsAddress(text, start)) breaks.add(was[colon] ?? 0);
    for (const { 0: slash, index } of text.matchAll(SLASHES)) {
      if (yaml || startsAddress(text, index)) breaks.add((was[index + slash.length - 1] ?? 0) + 1);
    }
  }
  const parts: string[] = [];
  let end = 0;
  for (const at of [...breaks].sort((a, b) => a - b)) {
    parts.push(source.slice(end, at));
    end = at;
  }
  return [...parts, source.slice(end)].join(JOINER);
}

/** Takes the joiners out of the words of the drawn diagram, so that an address copied from it works. */
export function withPlainWords(drawn: HTMLElement): void {
  const words = drawn.ownerDocument.createTreeWalker(drawn, 4 /* NodeFilter.SHOW_TEXT */);
  while (words.nextNode()) {
    const node = words.currentNode;
    if (node.parentElement?.localName !== "style" && node.nodeValue?.includes(JOINER)) {
      node.nodeValue = node.nodeValue.replaceAll(JOINER, "");
    }
  }
}
