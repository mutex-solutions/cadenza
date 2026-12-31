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
const goesOn = /(?![_.]*(?:![[#]|(?=[*~<])(?:[*~_.]|<[^<>]*>)+(?:[\p{L}\p{N}[\\&`#@/({=+$%^-]|![[#])))/u.source;
// Markdown can link the part after an underscore as an email, as in @a_b!@example.org.
const mailLabel = /[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?/.source;
const mailRest = /[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]{0,63}@/.source;
// The start of a line, behind its space and the marks of lists, quotes, headings and tasks. A tab further on starts no email.
const lineStart = /(?:^|\n)(?:[^\S\n]|>|(?:[-+*]|\d{1,9}[.)]|#{1,6})(?=[^\S\n]))*/.source;
// A drawn summary can still hold literal list and table markup. A box alone or a pipe in a sentence is not a boundary.
const taskStart = /(?:^|\n)[ \t>]*(?:[-+*]|\d{1,9}[.)])[ \t]+\[[ \txX]\][ \t]*/.source;
const rowStart = /(?:^|\n)(?:[ \t]*:?-+:?[ \t]*\|)+[ \t]*:?-+:?[ \t]*\n[^\n@`\\]*\|[ \t]*/.source;
// The page looks for a web address before an email. This one ends before a backtick, which then begins code.
const wwwAddress = /www\.[-a-zA-Z0-9@:%._+~#=]{1,256}\.[a-z]/.source;
const emailInName = /[a-z0-9_.-]{1,30}_[a-z0-9]/.source + mailRest + `${mailLabel}(?:\\.${mailLabel})+(?![\\w-])`;
// What a link goes to ends somewhere near: many links with no end are not each read to the end of the text.
const destination = /\([^)]{0,2048}\)/.source;
// Links and references, also those that lead nowhere: no name in them counts, whatever marks stand before.
const linkLike = `\\[(?!\\^)[^[\\]\\n]*\\](?:${destination}|\\[[^\\]\\n]*\\])`;
const name = `(?:^|\\s)(?![([{*~]*${linkLike})[([{*~]*@(?!${emailInName})(?!(?:${excluded})${boundary})${handle}${boundary}${goesOn}`;

// Tags that begin a block of HTML up to the next blank line, as on the server.
const blockTags =
  `address article aside base basefont blockquote body caption center col colgroup dd details dialog dir div dl dt fieldset figcaption
figure footer form frame frameset h[1-6r] head header html iframe legend li link main menu menuitem meta nav noframes ol optgroup option
p param search section summary table tbody td tfoot th thead title tr track ul`
    .split(/\s+/)
    .join("|");
const toBlankLine = /[^\n]*(?:\n(?![ \t]*(?:\n|$))[^\n]*)*/.source;

// Replies may contain literal Markdown even when the post has already been rendered.
// Consume markup without capturing a handle. Keep the pattern portable to the phone's WebView.
const address = new RegExp(`(?:(?:https?|ftp):\\/\\/|(?=${wwwAddress}))[^\\s<\`]+`);
const tickMail =
  `(?!${wwwAddress})` + /[a-zA-Z0-9](?=[^\s@]{0,62}`)/.source + `${mailRest}${mailLabel}(?:\\.${mailLabel})+(?![\\w-]|\\.[a-zA-Z0-9])`;
const skip = [
  // A fenced block can also be nested in a list or quote. If unsure where it ends, leave it plain.
  /(?:^|\n)```(?!`)[^\n]*\n[\s\S]*?(?=\n```[ \t]*(?:\n|$))\n```/,
  /(?:```|~~~)[\s\S]*/,
  // A mark after a backslash is only that mark.
  /\\[!-/:-@[-`{-~]/,
  // A web address: its brackets begin no link, and a backtick after it can begin code.
  address,
  // An email in angle brackets.
  new RegExp(`<${mailRest}${mailLabel}(?:\\.${mailLabel})*>`),
  /(?:^|\n)\|[^\n]*/,
  // A backtick in an email is one of its letters, as on the page: x`@example.org begins no code.
  new RegExp(`(?:${lineStart}|${taskStart}|${rowStart}|[ *_~(]|\`[^\`]+\`)${tickMail}`),
  /``[\s\S]*?``|`[^`]*`/,
  /(?:^|\n\n)(?: {4}|\t)[^\n]*(?:\n(?: {4}|\t)[^\n]*)*/,
  // Links, pictures, references and their definitions, including a title on the next line.
  new RegExp(`\\s?${linkLike}|\\s?\\[(?!\\^)[^[\\]\\n]*\\](?::[^\\n]*(?:\\n[ \\t]+[^\\n]*)?|(?=\\n\\n\\[))`),
  // In open brackets, which may become a link, the page looks for no email: the next backtick begins code.
  /\[[^[\]`@<\\\n]*(?=`)/,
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

const taskBeforeMail = new RegExp(/^\[[ \txX]\][ \t]*/.source + `(?=${tickMail})`);
const cellBeforeMail = new RegExp(/(^|[^\\])\|[ \t]*/.source + `(?=${tickMail})`, "g");
const spaces = (part: string) => " ".repeat(part.length);
// Stop before the first backtick so the next match can read the code span it may open.
const beforeTick = new RegExp(`(?=${tickMail})` + /([^`]+)(?=`)/.source);
const inlineParts = new RegExp([address, /\\./, /``[^`]*``|`[^`]*`/, /[[\]]/, beforeTick].map((part) => part.source).join("|"), "g");
const mask = (text: string) => "#".repeat(text.length);
const label = (text: string) => text.trim().replace(/\s+/g, " ").toLowerCase();

/** Raw replies have no rendered Markdown. Mask non-prose without moving the offsets of the writer's words. */
export function mentionProse(text: string): string {
  const labels = new Set<string>();
  const reader = lineReader();
  let depth = 0;
  const lines = text.split("\n").map((line) => {
    if (reader.isCode(line)) return mask(line);
    const def = /^ {0,3}\[(?!\^)([^\]]+)\]:\s*\S/.exec(line);
    if (def?.[1]) {
      labels.add(label(def[1]));
      reader.endParagraph();
      return line;
    }
    if (reader.startsBlock()) depth = 0;
    if (line.includes("`")) {
      // Only a first child of a list item can start with a task box. Treat its end and cell starts as spaces.
      const task = reader.taskStart();
      if (task >= 0) line = line.slice(0, task) + line.slice(task).replace(taskBeforeMail, spaces);
      if (reader.tableRow()) line = line.replace(cellBeforeMail, (part, before: string) => before + spaces(part.slice(before.length)));
    }
    // A name inside brackets does not close them. Keep the backtick for the code reader, but break the email before it.
    if (depth || line.includes("[") || line.includes("|")) {
      line = line.replace(inlineParts, (part: string, prefix: string | undefined, at: number) => {
        if (part === "[") depth++;
        else if (part === "]") depth = Math.max(0, depth - 1);
        else if (prefix) {
          let i = at;
          while (i && line[i - 1] === "\t") i--;
          if (depth || line[i - 1] === "]" || line[i - 1] === "|") return mask(prefix);
        }
        return part;
      });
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
