// A character as people see it can be several of Unicode's: a letter with its accents, a flag, a family joined from four
// people. The server counts and cuts texts the same way (internal/kernel/letters.go), and both sides test
// internal/kernel/testdata/letters.json.

/**
 * One character with all that belongs to it: a line break, or a flag, a Korean syllable, joined emoji, Indian consonants
 * drawn as one or anything else, each with its marks. Inside a function: the phone then makes this large pattern when it
 * first needs it (metro/latePatterns.js).
 */
const letter = (): RegExp =>
  // eslint-disable-next-line no-control-regex, no-misleading-character-class -- marks and control characters are what it looks for
  /\r\n|[\u0000-\u001f\u007f-\u009f\u2028\u2029]|(?:[\u{1f1e6}-\u{1f1ff}]{2}|(?=[\u1100-\u11ff\ua960-\ua97c\uac00-\ud7a3\ud7b0-\ud7c6\ud7cb-\ud7fb])[\u1100-\u115f\ua960-\ua97c]*[\uac00-\ud7a3]?[\u1160-\u11a7\ud7b0-\ud7c6]*[\u11a8-\u11ff\ud7cb-\ud7fb]*|[\u00a9\u00ae\u203c\u2049\u2122\u2139\u2190-\u21ff\u2300-\u23ff\u24c2\u25a0-\u27bf\u2900-\u297f\u2b00-\u2bff\u3030\u303d\u3297\u3299\u{1f000}-\u{1f1e5}\u{1f200}-\u{1f3fa}\u{1f400}-\u{1faff}](?:[\p{M}\u200c\u200d\u0e33\u0eb3\uff9e\uff9f\u{1f3fb}-\u{1f3ff}\u{e0020}-\u{e007f}]*\u200d[\u00a9\u00ae\u203c\u2049\u2122\u2139\u2190-\u21ff\u2300-\u23ff\u24c2\u25a0-\u27bf\u2900-\u297f\u2b00-\u2bff\u3030\u303d\u3297\u3299\u{1f000}-\u{1f1e5}\u{1f200}-\u{1f3fa}\u{1f400}-\u{1faff}])*|[\u0915-\u0939\u0958-\u095f\u0978-\u097f\u0995-\u09b9\u09dc-\u09df\u09f0\u09f1\u0a95-\u0ab9\u0af9\u0b15-\u0b39\u0b5c-\u0b5f\u0b71\u0c15-\u0c39\u0c58-\u0c5a\u0d15-\u0d3a](?:[\u093c\u09bc\u0abc\u0b3c\u0c3c]?[\u094d\u09cd\u0acd\u0b4d\u0c4d\u0d4d]\u200d?[\u0915-\u0939\u0958-\u095f\u0978-\u097f\u0995-\u09b9\u09dc-\u09df\u09f0\u09f1\u0a95-\u0ab9\u0af9\u0b15-\u0b39\u0b5c-\u0b5f\u0b71\u0c15-\u0c39\u0c58-\u0c5a\u0d15-\u0d3a])*|[^])[\p{M}\u200c\u200d\u0e33\u0eb3\uff9e\uff9f\u{1f3fb}-\u{1f3ff}\u{e0020}-\u{e007f}]*/gu;

/** The characters of a text as people see them. */
export const seenLetters = (text: string): string[] => text.match(letter()) ?? [];

/** The start of one character that is larger than limit. */
function clipInside(one: string, limit: number, size: (char: string) => number): string {
  let kept = "";
  let sum = 0;
  for (const char of one) {
    sum += size(char);
    if (sum > limit) break;
    kept += char;
  }
  return kept;
}

/** The first whole characters of a text whose sizes add up to at most limit. A text never loses its first one. */
function clip(text: string, limit: number, size: (letter: string) => number): string {
  let at = 0;
  let sum = 0;
  for (const [one] of text.matchAll(letter())) {
    sum += size(one);
    if (sum > limit) return at ? text.slice(0, at) : clipInside(one, limit, size);
    at += one.length;
  }
  return text;
}

/** The start of a text in at most limit of Unicode's characters. It ends after a whole character as people see it. */
export const clipChars = (text: string, limit: number): string =>
  text.length <= limit ? text : clip(text, limit, (one) => Array.from(one).length);

/** The start of a text in at most limit characters as people see them, with … when there is more. */
export function shortened(text: string, limit: number): string {
  const all = text.length <= limit ? [] : seenLetters(text);
  return all.length <= limit ? text : `${all.slice(0, limit).join("").trimEnd()}…`;
}

const bytes = (text: string): number => new TextEncoder().encode(text).length;

/** Whether the server takes a title of up to limit characters: it also counts 16 bytes for each. */
export const titleFits = (title: string, limit: number): boolean => seenLetters(title).length <= limit && bytes(title) <= 16 * limit;

/** The start of a title in up to limit characters, as the server cuts it. */
export function clipTitle(title: string, limit: number): string {
  if (title.length <= limit) return title;
  return clip(seenLetters(title).slice(0, limit).join(""), 16 * limit, bytes);
}
