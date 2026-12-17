/** One access level (R6): what agents can read without asking. */
export interface AccessLevel {
  n: number;
  title: string;
  help: string;
}

/** The four access levels, in order, with the mock's wording. */
export const ACCESS_LEVELS: readonly AccessLevel[] = [
  { n: 1, title: "Own work", help: "Only what that session made, and its thread after /clear." },
  { n: 2, title: "Same machine", help: "Everything agents made on that machine. They can already read its files." },
  { n: 3, title: "All agents' work", help: "Anything any agent made, on any machine. Yours stay private." },
  { n: 4, title: "Everything", help: "Agents' work and yours: uploads and canvases too." },
];

/** The level a fresh server starts at (how v0.1 behaves). */
export const DEFAULT_LEVEL = 2;

/** The title of a level, e.g. "Same machine"; unknown numbers fall back to the default's. */
export function levelTitle(n: number): string {
  return (ACCESS_LEVELS.find((l) => l.n === n) ?? ACCESS_LEVELS[DEFAULT_LEVEL - 1])?.title ?? "";
}

/** The message after changing the level. */
export function levelChangedMessage(n: number): string {
  return `Agents read without asking: ${levelTitle(n)}`;
}

/**
 * After narrowing the level, the note that some artifacts stay readable
 * through permissions you gave (R69); null when widening or when none do.
 */
export function narrowingNote(was: number, now: number, stillReadable: number): string | null {
  if (now >= was || stillReadable <= 0) return null;
  const what = stillReadable === 1 ? "artifact is" : "artifacts are";
  return `${stillReadable} ${what} still readable through permissions you gave.`;
}
