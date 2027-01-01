// The owner's note goes into a live draft first. Leaving the editor asks the server to keep that draft as a version.
import type { Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { sameText, type DraftText } from "./draftTexts.ts";
import type { NoteHoldState } from "./noteHoldState.ts";

/** The owner's live draft. A title nobody touched here follows a rename on the server. */
export async function saveLiveDraft(client: Client, state: NoteHoldState, text: DraftText) {
  const { draftId, artifactId, base, newId, revision, baseVersion, onlyYou } = state;
  const out = await client.call("draft-save", {
    body: {
      ...(draftId ? { id: draftId } : { new_id: newId, artifact_id: artifactId }),
      ...text,
      revision,
      base_version: baseVersion,
      live: true,
      ...(!draftId && artifactId && base.title && { base_title: base.title }),
      ...(!draftId && !artifactId && onlyYou !== undefined && { only_you: onlyYou }),
    },
    keepalive: true,
  });
  const renamed = !draftId && artifactId && out.title && text.title === base.title;
  return { out, saved: renamed ? { ...text, title: out.title ?? text.title } : text };
}

export async function keepLiveDraft(client: Client, id: string, revision: number, keepalive: boolean, written: { written_on?: number }) {
  try {
    return await client.call("draft-publish", { params: { id }, query: { revision, keep: true, ...written }, keepalive, skipProbe: true });
  } catch {
    // Kept after five quiet minutes all the same.
    return undefined;
  }
}

/** The saves that got no answer. */
export type Tries = Pick<NoteHoldState, "unanswered" | "unansweredFirst" | "tried">;

const MOST_MARKS = 20;

/** Read back the draft or version before another send would displace a possible receipt. */
export const atLimit = ({ tried }: Tries): boolean => (tried?.length ?? 0) >= MOST_MARKS;

/** The last and the first of them, once a read has settled those in between. */
export const withoutMarks = ({ unanswered, unansweredFirst }: Tries): Tries => ({ unanswered, unansweredFirst });

/** Tells a text from another without keeping it: its length and two 32-bit sums. */
function sumOf(all: string): string {
  let a = 0x811c9dc5;
  let b = 0x1b873593;
  for (let i = 0; i < all.length; i++) {
    const c = all.charCodeAt(i);
    a = Math.imul(a ^ c, 0x01000193);
    b = Math.imul(b ^ c, 0x9e3779b1) + (b >>> 15);
  }
  return `${all.length}.${(a >>> 0).toString(36)}.${(b >>> 0).toString(36)}`;
}

const sumOfRest = ({ title, files }: DraftText): string => sumOf(JSON.stringify([title.normalize(), files.map((f) => [f.sha256, f.name])]));

/** A mark of a text: one of its body, and one of its title and files. */
const markOf = (text: DraftText): string => `${sumOf(text.body)}/${sumOfRest(text)}`;

/** Whether `theirs` is one of the texts that went out without an answer. */
export function wasTried({ unanswered, unansweredFirst, tried }: Tries, theirs: DraftText): boolean {
  return [unanswered, unansweredFirst].some((t) => t && sameText(t, theirs)) || !!tried?.includes(markOf(theirs));
}

/** Whether one of those texts has this body; the last and the first are known by more than a mark. */
export const triedBody = ({ tried }: Tries, body: string): boolean => {
  const mark = tried?.length ? `${sumOf(body)}/` : undefined;
  return !!mark && !!tried?.some((m) => m.startsWith(mark));
};

/** The files of those texts. One known only by a mark counts when `theirs` has its title and just its files. */
export function triedFiles({ unanswered, unansweredFirst, tried }: Tries, theirs: DraftText): FileRef[] {
  const mark = `/${sumOfRest(theirs)}`;
  const known = [unanswered, unansweredFirst, tried?.some((m) => m.endsWith(mark)) ? theirs : undefined];
  return known.flatMap((t) => t?.files ?? []);
}

/** The same tries with a mark of `text`, when none of them is it. */
function marked(tries: Tries, text: DraftText): Tries {
  return atLimit(tries) || wasTried(tries, text) ? tries : { ...tries, tried: [...(tries.tried ?? []), markOf(text)] };
}

/** The next text is stored separately. At the limit it cannot go out until a read settles these tries. */
export function storedTries(tries: Tries, next?: DraftText): Tries {
  const { unanswered = next, unansweredFirst, tried } = next && tries.unanswered ? marked(tries, next) : tries;
  return { ...(unanswered && { unanswered }), ...(unansweredFirst && { unansweredFirst }), ...(tried && { tried }) };
}

/** The saves without an answer once `text` goes out too. */
export function trying(tries: Tries, text: DraftText): Tries {
  if (atLimit(tries)) return tries;
  const { unanswered: last, unansweredFirst: first } = tries;
  if (!last || sameText(last, text)) return { ...tries, unanswered: text };
  if (!first) return { ...tries, unanswered: text, unansweredFirst: last };
  const { tried } = marked({ unansweredFirst: first, tried: tries.tried }, last);
  return { unanswered: text, unansweredFirst: first, ...(tried && { tried }) };
}
