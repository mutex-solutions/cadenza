// Where this browser keeps words that were not sent or saved yet, by source, so that they survive closing the tab. Every
// tab shares them: a tab notices that they were forgotten by the source's mark (unsentWords.ts).
import { read, write } from "./kept.ts";
import { forgetWords, kept, OLD_ANSWERS, placeOf, PREFIX } from "./unsentWords.ts";

/** "note" is the text of a canvas that saves itself (keptNotes.ts). */
type Kind = "answer" | "draft" | "note";

const nameOf = (source: string, kind: Kind, key: string) => `${placeOf(source)}${kind}/${key}`;

export const words = {
  nameOf,
  read: (source: string, kind: Kind, key: string): string | null => read(nameOf(source, kind, key)),
  /** False when the browser has no room or storage. */
  keep(source: string, kind: Kind, key: string, text: string): boolean {
    write(nameOf(source, kind, key), text);
    return read(nameOf(source, kind, key)) === text;
  },
  drop: (source: string, kind: Kind, key: string): void => write(nameOf(source, kind, key), null),
  all(source: string, kind: Kind): [string, string][] {
    const prefix = nameOf(source, kind, "");
    return kept(prefix).map((k) => [k.slice(prefix.length), read(k) ?? ""]);
  },
  /** The sources something may be kept for. */
  sources: (): string[] => [...new Set(kept(PREFIX).map((k) => decodeURIComponent(k.slice(PREFIX.length).split("/")[0] ?? "")))],
};

/** What a tab opened before 0.3.5 holds of an answer. */
export function oldAnswer(key: string): string | null {
  try {
    return sessionStorage.getItem(OLD_ANSWERS + key);
  } catch {
    return null;
  }
}

export function dropOldAnswer(key: string): void {
  if (oldAnswer(key) !== null) sessionStorage.removeItem(OLD_ANSWERS + key);
}

/** Someone signed in to another source: what anyone else wrote there goes. Without a name it may be anyone. */
export function enterSource(source: string, account: string | undefined): void {
  const who = `${placeOf(source)}who`;
  if (account && read(who) === account) return;
  forgetWords(source);
  if (account) write(who, account);
}
