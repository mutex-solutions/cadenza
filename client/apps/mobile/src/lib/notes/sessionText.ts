// What an open note says when something is in the way, and the pure steps of its session.
import type { DraftText } from "@cadenza/app-state";
import { sameFiles, sameNote, sameWords } from "./sameNote";
import type { SessionDeps, SessionState } from "./sessionState";
import type { NoteRecord } from "./store";

export const EMPTY: DraftText = { title: "", body: "", files: [] };

export const isEmpty = (t: DraftText) => !t.title.trim() && !t.body.trim() && t.files.length === 0;

export const DELETED = "This note was deleted somewhere else. What you write now becomes a new note.";
export const NOT_WRITTEN = "Couldn't save on this phone. Free up some space and try again.";
export const CLOSED = "You signed out, so changes to this note are no longer saved or sent.";

/**
 * How far words are that the source doesn't have: "Saved on this phone" only when its file has them all. refusal: why the
 * phone refused the file.
 */
export function restsAt(text: DraftText, filed?: DraftText, refusal?: string, error?: string): Pick<SessionState, "status" | "error"> {
  if (refusal !== undefined) return { status: "failed", error: refusal };
  return { status: filed && sameNote(filed, text) ? "onPhone" : "saving", error };
}

/** What a note shows of its file, before its source is asked. */
export const stateOf = ({ text, artifactId, closed }: NoteRecord, owner: SessionState["owner"]): Partial<SessionState> => ({
  loaded: true,
  text,
  status: "saved",
  artifactId,
  owner,
  closed,
});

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
