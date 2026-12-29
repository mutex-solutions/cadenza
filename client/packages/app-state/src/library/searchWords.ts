// The words library search compares, for searching on the device. The server's rules (internal/pkg/searchtext), so
// a search finds the same with and without it; both are tested with the same cases.
const MAX_WORDS = 8;
const MAX_LETTERS = 64;
const MAX_PIECES = 16;

// A letter, digit or sign (an emoji) with its accents, vowel and tone signs. U+FFFD stands for broken text, and a
// variation selector only picks how a sign is drawn.
const LETTER = "(?!\\ufffd)[\\p{L}\\p{Nd}\\p{So}](?:(?![\\u180b-\\u180d\\u180f\\ufe00-\\ufe0f\\u{e0100}-\\u{e01ef}])[\\p{Mn}\\p{Mc}])*";
const LETTERS = new RegExp(LETTER, "gu");
const RUN = new RegExp(`(?:${LETTER})+`, "gu");
// The next two stay inside functions: the phone then makes these large patterns when it first needs them (metro/latePatterns.js).
/** Scripts written without spaces between words, and signs. The marks listed belong to Japanese. */
const isDense = (letter: string): boolean =>
  /^[\p{So}\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Bopomofo}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}〆ーｰﾞﾟ]/u.test(
    letter,
  );
// In other scripts a mark makes another letter (が is not か), so only these lose theirs.
const withoutAccents = (text: string): string => text.replace(/([\p{Script=Latin}\p{Script=Greek}])[\u0300-\u036f]+/gu, "$1");
/** Letters Unicode does not split into a letter and an accent. */
const STROKES: Record<string, string> = { đ: "d", ł: "l", ø: "o", ı: "i" };

/** Letter by letter, as the server does: on a whole text JavaScript also adds a dot to İ's i and ends words in ς. */
function lower(text: string): string {
  const letters = Array.from(text.normalize("NFC"), (c) => (c === "İ" ? "i" : c.toLowerCase()));
  return letters.join("").normalize("NFC");
}

/** Lowercased text without the accents of Latin and Greek letters. */
function plain(text: string): string {
  return withoutAccents(text.normalize("NFD"))
    .replace(/[đłøı]/g, (c) => STROKES[c] ?? c)
    .normalize("NFC");
}

const split = (text: string): string[] => lower(text).match(RUN) ?? [];
const cut = (word: string): string => Array.from(word).slice(0, MAX_LETTERS).join("");

/** The words of a run: letters of scripts with spaces stay together, every other letter makes a pair with each neighbour. */
function tokens(run: string, index: boolean): string[] {
  const letters = run.match(LETTERS) ?? [];
  const dense = letters.map(isDense);
  const out: string[] = [];
  let word = "";
  letters.forEach((l, i) => {
    const last = i === letters.length - 1;
    if (!dense[i]) word += l;
    if (word && (last || dense[i + 1])) {
      out.push(word);
      word = "";
    }
    // A pair is found by its first letter too, so only the last letter is also a word of its own.
    if (dense[i] && last && (index || i === 0)) out.push(l);
    if (!last && (dense[i] || dense[i + 1])) out.push(l + letters[i + 1]);
  });
  return out;
}

/** The words of a search. One with accents keeps its tone; one without finds both. Signs alone (%) are kept as they are. */
export function queryWords(q: string): string[] {
  const words = split(q);
  const all = words.length ? words : lower(q).split(/\s+/).filter(Boolean);
  return [...new Set(all.map(cut))].slice(0, MAX_WORDS);
}

/** The words a title is found by: each as written and, after an accented one, without its accents. */
export function indexWords(title: string): string[] {
  return [...new Set(split(title).flatMap((run) => tokens(run, true).flatMap((w) => [cut(w), cut(plain(w))])))];
}

// The other Vietnamese tone position, as on the server. Only an open syllable has this choice.
const TONE_PAIR =
  /^((?:ch|kh|ng|nh|ph|th|tr|[bcdđghklmnrstvx])?)([ou])([\u0300\u0301\u0303\u0309\u0323]?)([aey])([\u0300\u0301\u0303\u0309\u0323]?)$/u;
function spellings(piece: string): string[] {
  const m = TONE_PAIR.exec(piece.normalize("NFD"));
  if (!m || (m[2] === "u") !== (m[4] === "y") || (m[3] === "") === (m[5] === "")) return [piece];
  return [piece, `${m[1]}${m[2]}${m[5]}${m[4]}${m[3]}`.normalize()];
}

/** Whether a title, as indexWords gives it, has the word of a search. */
export function hasWord(title: readonly string[], word: string): boolean {
  const pieces = [...new Set(split(word).flatMap((run) => tokens(run, false).map(cut)))].slice(0, MAX_PIECES);
  return pieces.length > 0 && pieces.every((p) => spellings(p).some((s) => title.some((t) => t.startsWith(s))));
}

/** Whether a text has every word of a search, each as any part of it. */
export function textHas(text: string, query: string): boolean {
  const name = searchName(text);
  return queryWords(query).every((w) => name.includes(w));
}

/** The text a word may be any part of: a name as written, then without accents. */
export function searchName(name: string): string {
  const text = lower(name);
  const bare = plain(text);
  if (bare === text) return text;
  const others = split(text).flatMap((w) => spellings(w).slice(1));
  return [text, bare, ...others].join("\n");
}

/** Whether each word of a query starts a word of a person's @name or name, whatever the accents: whom the server offers. */
export function fitsPerson(who: { handle: string; name: string }, query: string): boolean {
  const bare = (text: string) => split(plain(lower(text))).map(cut);
  const words = bare(query);
  const theirs = bare(`${who.handle} ${who.name}`);
  return words.length ? words.every((w) => theirs.some((t) => t.startsWith(w))) : !query.trim();
}
