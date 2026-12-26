// Where this browser keeps words that were not sent or saved yet, by source, so that they survive closing the tab. Every
// tab shares them: a tab notices that they were forgotten by the source's mark (unsentWords.ts). Each carries the sign-in
// it was written under, and what carries another one is never read, only deleted.
import { read, write } from "./kept.ts";
import { forgetWords, kept, OLD_ANSWERS, placeOf, PREFIX, signInOf } from "./unsentWords.ts";

/** "note" is the text of a canvas that saves itself (keptNotes.ts). */
type Kind = "answer" | "draft" | "note";

const nameOf = (source: string, kind: Kind, key: string) => `${placeOf(source)}${kind}/${key}`;

/** The sign-in, first in the JSON. In a list, so that a tab of an older version doesn't take it for an answer's words. */
const BY = /^\{"by":\["([^"]*)"\],?/;
const signed = (text: string, by: string) => (text.startsWith("{") ? `{"by":["${by}"]${text === "{}" ? "" : ","}${text.slice(1)}` : text);

/** What is kept under a name for the sign-in there is now. One without a sign-in is from an older version. */
function readOwn(source: string, name: string): string | null {
  const text = read(name);
  const by = text && BY.exec(text);
  if (!by) return text;
  // Asked after the text was read: newer text is never taken for older.
  if (by[1] === signInOf(source)) return text.replace(BY, "{");
  write(name, null);
  return null;
}

export const words = {
  nameOf,
  read: (source: string, kind: Kind, key: string): string | null => readOwn(source, nameOf(source, kind, key)),
  /** by: the sign-in the text was written under. False when the browser has no room or storage, or that one is over. */
  keep(source: string, kind: Kind, key: string, text: string, by = signInOf(source)): boolean {
    write(nameOf(source, kind, key), signed(text, by));
    return readOwn(source, nameOf(source, kind, key)) === text;
  },
  drop: (source: string, kind: Kind, key: string): void => write(nameOf(source, kind, key), null),
  all(source: string, kind: Kind): [string, string][] {
    const prefix = nameOf(source, kind, "");
    return kept(prefix).flatMap((k): [string, string][] => {
      const text = readOwn(source, k);
      return text === null ? [] : [[k.slice(prefix.length), text]];
    });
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
