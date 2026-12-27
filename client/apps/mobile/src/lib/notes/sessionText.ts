// What an open note says when something is in the way, and the pure steps of its session.
import type { DraftText } from "@cadenza/app-state";
import { sameFiles, sameWords } from "./sameNote";
import type { SessionDeps } from "./sessionState";

export const EMPTY: DraftText = { title: "", body: "", files: [] };

export const isEmpty = (t: DraftText) => !t.title.trim() && !t.body.trim() && t.files.length === 0;

export const DELETED = "This note was deleted somewhere else. What you write now becomes a new note.";
export const NOT_WRITTEN = "Couldn't save on this phone. Free up some space and try again.";
export const CLOSED = "You signed out, so changes to this note are no longer saved or sent.";

/** What the note is once the editor took `next`: the editor tells of it too, and of letters typed right after it. */
export function afterApply(now: DraftText, next: DraftText, from: DraftText, merge: SessionDeps["merge"]): DraftText {
  const files = sameFiles(now, from) ? next.files : merge(from, now, next).text.files;
  return { ...(sameWords(now, from) ? next : now), files };
}

/** The answer, or false when it isn't there after ms. */
export function within(answer: Promise<boolean>, ms: number, d: Pick<SessionDeps, "setTimer" | "clearTimer">): Promise<boolean> {
  return new Promise((done) => {
    const late = d.setTimer(() => done(false), ms);
    void answer.then((said) => {
      d.clearTimer(late);
      done(said);
    });
  });
}
