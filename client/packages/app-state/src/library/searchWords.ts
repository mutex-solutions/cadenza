// The words library search compares, for searching on the device. The server's rules (internal/pkg/searchtext), so
// a search finds the same with and without it; both are tested with the same cases.
const MAX_WORDS = 8;
const MAX_LETTERS = 64;

const WORD = /[\p{L}\p{Nd}][\p{L}\p{Nd}\u0300-\u036f]*/gu;
// In other scripts a mark makes another letter (が is not か), so only these lose theirs.
const ACCENTED = /([\p{Script=Latin}\p{Script=Greek}])[\u0300-\u036f]+/gu;
/** Letters Unicode does not split into a letter and an accent. */
const STROKES: Record<string, string> = { đ: "d", ł: "l", ø: "o", ı: "i" };

/** Letter by letter, as the server does: on a whole text JavaScript also adds a dot to İ's i and ends words in ς. */
function lower(text: string): string {
  const letters = Array.from(text.normalize("NFC"), (c) => (c === "İ" ? "i" : c.toLowerCase()));
  return letters.join("").normalize("NFC");
}

/** Lowercased text without the accents of Latin and Greek letters. */
function plain(text: string): string {
  return text
    .normalize("NFD")
    .replace(ACCENTED, "$1")
    .replace(/[đłøı]/g, (c) => STROKES[c] ?? c)
    .normalize("NFC");
}

const split = (text: string): string[] => lower(text).match(WORD) ?? [];
const cut = (word: string): string => Array.from(word).slice(0, MAX_LETTERS).join("");

/** The words of a search. One with accents finds only itself; one without finds both. */
export function queryWords(q: string): string[] {
  return [...new Set(split(q).map(cut))].slice(0, MAX_WORDS);
}

/** The words a title is found by: each as written and, after an accented one, without its accents. */
export function indexWords(title: string): string[] {
  return [...new Set(split(title).flatMap((w) => [cut(w), cut(plain(w))]))];
}

/** The text a word may be any part of: a name as written, then without accents. */
export function searchName(name: string): string {
  const text = lower(name);
  const bare = plain(text);
  return bare === text ? text : `${text}\n${bare}`;
}
