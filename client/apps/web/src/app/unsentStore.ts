// Where this browser keeps words that were not sent or saved yet, by source, so that they survive closing the tab. Every
// tab shares them: a tab notices that they were forgotten by the source's mark (unsentWords.ts). Each carries the sign-in
// it was written under, and what carries another one is never read.
import { read, write } from "./kept.ts";
import {
  bare,
  forgetWords,
  kept,
  markOf,
  nameOfPlace,
  noteServer,
  OLD_ANSWERS,
  placeOf,
  PREFIX,
  readOwn,
  SERVERS,
  signed,
  signInAt,
  UNKNOWN,
} from "./unsentWords.ts";

/** "note" is the text of a canvas that saves itself (keptNotes.ts), "form" a filled-in template or block. */
type Kind = "answer" | "draft" | "note" | "drawing" | "form";

const nameOf = (source: string, kind: Kind, key: string) => `${placeOf(source)}${kind}/${key}`;

export const OLD_SERVER_NOTICE = "Another server is at this address now. Unsent notes for the old one stay in this browser.";

export const words = {
  nameOf,
  read: (source: string, kind: Kind, key: string): string | null => readOwn(source, nameOf(source, kind, key)),
  /** by: the sign-in the text was written under. False when the browser has no room or storage, or that one is over. */
  keep(source: string, kind: Kind, key: string, text: string, by = signInAt(markOf(source))): boolean {
    // Nobody can say whose text is there, so it is not written over.
    if (by.startsWith(UNKNOWN) || markOf(source).startsWith(UNKNOWN)) return false;
    // Late words go to the server they were written for, whichever is there now.
    const [signIn = "", server = ""] = by.split("|");
    // Forgotten since, here or in another tab: nobody could read them.
    if (signIn !== signInAt(markOf(source)).split("|")[0]) return false;
    const place = `${bare(source)}|${server}`;
    const name = nameOf(place, kind, key);
    write(name, signed(text, signIn));
    return readOwn(place, name) === text;
  },
  /** Another sign-in's under the same name stays. */
  drop(source: string, kind: Kind, key: string): void {
    const name = nameOf(source, kind, key);
    if (readOwn(source, name) !== null) write(name, null);
  },
  all(source: string, kind: Kind): [string, string][] {
    const prefix = nameOf(source, kind, "");
    return kept(prefix).flatMap((k): [string, string][] => {
      const text = readOwn(source, k);
      return text === null ? [] : [[k.slice(prefix.length), text]];
    });
  },
  /** The sources something may be kept for. A server that isn't there now has its own name (unsentWords.ts). */
  sources: (): string[] => [...new Set(kept(PREFIX).map(nameOfPlace))],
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

/** One account name for the address, whichever server is there. */
const whoKey = (source: string) => `${placeOf(`${source}|`)}who`;

/**
 * Who signed in to another source last, at the server that is there now; null once they signed out. Every tab says the
 * same, also one that goes on in the place of the server before.
 */
export function personAt(source: string): string | null {
  const who = read(whoKey(source));
  const [first, now] = (read(SERVERS + source) ?? "").split(" ");
  return who && placeOf(`${source}|${now === first ? "" : (now ?? "")}`) + who;
}

/**
 * Someone signed in to another source: what anyone else wrote there goes. Without a name it may be anyone. server is its
 * own id: at another server than before, what this person wrote waits in its place for the one it was for.
 */
export function enterSource(source: string, account: string | undefined, server?: string): void {
  const who = whoKey(source);
  if (!account || read(who) !== account) forgetWords(source);
  noteServer(source, server);
  if (account) write(who, account);
}
