import type { SharedWith } from "@cadenza/app-transport/api";
import { lineReader } from "./mentionLines.ts";
import type { Owner } from "./theirRow.ts";

/** Only current people can light up, never unresolved names or pending decisions. */
export function mentionPeople(people: SharedWith[] = [], owner?: Owner) {
  const all = new Map<string, SharedWith>();
  for (const p of people) if (p.person?.handle && !p.closed && (p.state === "in" || p.state === "invited")) all.set(p.person.handle, p);
  if (owner?.handle) all.set(owner.handle, { role: "owner", state: "in", person: { id: "", server: "", ...owner } });
  return all;
}

/** Candidate in running prose, not part of an address. The apps still require a person on this original. */
const excluded =
  `charset container counter-style font-face font-feature-values import keyframes layer media namespace starting-style supports
apply extend forward include mixin tailwind abstract deprecated override param params return returns see since throws todo typedef
ts-check ts-expect-error ts-ignore ts-nocheck autowired bean component entity interface nonnull nullable classmethod dataclass property staticmethod 2x 3x`
    .split(/\s+/)
    .join("|");
// As on the server, punctuation ends a name unless it continues an address, code or the handle itself.
const boundary = /(?=\.*(?:$|\s(?![ \t]*\{)|:(?=\s|[*_]|$)|(?![.\-_:/\\@([{=+#$%&`^])[\p{P}\p{S}]))/u.source;
const handle = /(?![a-z0-9_.-]*(?:[.-]_|_[.-]))([a-z0-9][a-z0-9_.-]{0,30}[a-z0-9_-])/.source;
// A mark or tag that isn't drawn can stand between two parts of one word: @ma**i** is no @ma. A picture counts as a part.
// mentionProse has # for a link's or picture's words.
const goesOn = /(?![_.]*(?:![[#]|(?=[*~<])(?:[*~_.]|<[^<>]*>)+(?:[\p{L}\p{N}[\\&`#-]|![[#])))/u.source;
// Markdown can link the part after an underscore as an email, as in @a_b!@example.org.
const mailLabel = /[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?/.source;
const emailInName =
  /[a-z0-9_.-]{1,30}_[a-z0-9][a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]{0,63}@/.source + `${mailLabel}(?:\\.${mailLabel})+(?![\\w-])`;
const name = /(?:^|\s)[([{*~]*@/.source + `(?!${emailInName})(?!(?:${excluded})${boundary})${handle}${boundary}${goesOn}`;

// Tags that begin a block of HTML up to the next blank line, as on the server.
const blockTags =
  `address article aside base basefont blockquote body caption center col colgroup dd details dialog dir div dl dt fieldset figcaption
figure footer form frame frameset h[1-6r] head header html iframe legend li link main menu menuitem meta nav noframes ol optgroup option
p param search section summary table tbody td tfoot th thead title tr track ul`
    .split(/\s+/)
    .join("|");
const toBlankLine = /[^\n]*(?:\n(?![ \t]*(?:\n|$))[^\n]*)*/.source;

// What a link goes to ends somewhere near: many links with no end are not each read to the end of the text.
const destination = /\([^)]{0,2048}\)/.source;

// Replies may contain literal Markdown even when the post has already been rendered.
// Consume markup without capturing a handle. Keep the pattern portable to the phone's WebView.
const skip = [
  // A fenced block can also be nested in a list or quote. If unsure where it ends, leave it plain.
  /(?:^|\n)```(?!`)[^\n]*\n[\s\S]*?(?=\n```[ \t]*(?:\n|$))\n```/,
  /(?:```|~~~)[\s\S]*/,
  /``[\s\S]*?``|`[^`]*`/,
  /(?:^|\n\n)(?: {4}|\t)[^\n]*(?:\n(?: {4}|\t)[^\n]*)*/,
  /(?:^|\n)\|[^\n]*/,
  // Links, pictures, references and their definitions, including a title on the next line.
  new RegExp(`\\s?\\[(?!\\^)[^[\\]\\n]*\\](?:${destination}|\\[[^\\]\\n]*\\]|:[^\\n]*(?:\\n[ \\t]+[^\\n]*)?|(?=\\n\\n\\[))`),
  /<!--[\s\S]*?(?:-->|$)/,
  /<(?:div|script|[cC][oO][dD][eE]|[aA])\b[\s\S]*?(?:<\/(?:div|script|[cC][oO][dD][eE]|[aA])>|$)/,
  /<[a-zA-Z](?:[^<>"']|"[^"]*"|'[^']*')*>/,
  // An underscore may close emphasis rather than belong to the name.
  /(?:^|\s)_[^\n_]*_[^\n_]*@[a-z0-9.-]+_/,
];
const htmlBlocks = [
  /(?:^|\n) {0,3}<(?:\/ *)?/.source + `(?:${blockTags})(?=[ \\r\\n>]|\\/>|$)` + toBlankLine,
  // A tag on a line of its own starts a block. With the slash against the name, it takes no attributes.
  /(?:^|\n[ \t]*\n) {0,3}<(?!\/ *(?:pre|script|style)\b)(?:\/[a-zA-Z][a-zA-Z0-9-]* *\/?|(?:\/ +)?[a-zA-Z][^<>\t\n]*)> *\r?\n/.source +
    toBlankLine,
];
export const mentionPattern = [...htmlBlocks, ...skip.map((part) => part.source), name].join("|");

/** What the page draws straight after a name when its word goes on there: @ma and a bold i are read as @mai. */
export const wordGoesOn = /^[-._]*[\p{L}\p{N}]/u.source;

const bracketed = new RegExp(`\\[([^\\][\\n]*)\\](?!:)(?:${destination}|\\[[^\\]\\n]*\\])?`, "g");

const mask = (text: string) => "#".repeat(text.length);
const label = (text: string) => text.trim().replace(/\s+/g, " ").toLowerCase();

/** Raw replies have no rendered Markdown. Mask non-prose without moving the offsets of the writer's words. */
export function mentionProse(text: string): string {
  const labels = new Set<string>();
  const reader = lineReader();
  const lines = text.split("\n").map((line) => {
    if (reader.isCode(line)) return mask(line);
    const def = /^ {0,3}\[(?!\^)([^\]]+)\]:\s*\S/.exec(line);
    if (def?.[1]) {
      labels.add(label(def[1]));
      reader.endParagraph();
      return line;
    }
    // Space that belongs to a list or goes on with a paragraph must not look like code to the shared pattern.
    return line.trim() ? line.replace(/^[ \t]+/, (space) => (/^ {0,3}$/.test(space) ? space : "\u00a0".repeat(space.length))) : line;
  });
  // Leave backticks and definitions (including next-line titles) intact for the shared pattern.
  return lines.join("\n").replace(bracketed, (all: string, words: string) => {
    if (all.length > words.length + 2 || labels.has(label(words))) return mask(all);
    return all;
  });
}
