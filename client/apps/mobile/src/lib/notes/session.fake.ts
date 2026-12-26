// The source side of an open note, with a reply chosen by the test.
import { mergeNote, showAhead, type DraftText, type NoteSaved } from "@cadenza/app-state";
import type { NoteLink } from "./sessionState";

export const T = (title: string, body = ""): DraftText => ({ title, body, files: [] });
/** An older app's draft appeared; `text` is what was typed, with the latest version in it. */
export class Waits extends Error {
  constructor(readonly text?: DraftText) {
    super("waits");
  }
}
/** A stand-in for the note on its source: each save and read is answered by the test. */
export function fakeLink(start: { text?: DraftText; old?: { text: DraftText; updatedAt: number } } = {}) {
  const calls: string[] = [];
  let revision = 0;
  /** The text the source has. */
  let there = start.text;
  /** What was given and the editor may not have yet, as the hold keeps it. */
  let ahead: Parameters<typeof showAhead>[1] | undefined;
  const give = <T extends NoteSaved>(from: DraftText, out: T): T => {
    if (JSON.stringify(from) !== JSON.stringify(out.text))
      ahead = { other: { text: "Also changed elsewhere. Yours stayed.", version: link.version }, ...out, from };
    return out;
  };
  const link = {
    artifactId: undefined as string | undefined,
    owner: undefined as { handle: string; name: string } | undefined,
    version: 0,
    calls,
    saved: [] as DraftText[],
    old: undefined as { text: DraftText; updatedAt: number } | undefined,
    usedWith: undefined as DraftText | undefined,
    /** What the next save or refresh answers; without one the server takes mine as it is. */
    answer: undefined as ((mine: DraftText) => Promise<NoteSaved & { unkept?: boolean }>) | undefined,
    async open(mine?: DraftText) {
      calls.push("open");
      if (mine) give(mine, { text: start.text ?? T("") });
      return { text: start.text ?? T(""), version: link.version, old: start.old };
    },
    async save(mine: DraftText) {
      calls.push("save");
      const full = ahead ? mergeNote(ahead.from, mine, ahead.text, ahead.unkept).text : mine;
      const out = give(mine, link.answer ? await link.answer(full) : { text: full });
      revision++;
      link.saved.push(out.text);
      there = out.text;
      link.artifactId ??= "art1";
      return out;
    },
    async refresh(mine: DraftText) {
      calls.push("refresh");
      return give(mine, link.answer ? await link.answer(mine) : { text: mine });
    },
    async show(editor: Parameters<typeof showAhead>[0]) {
      const out = ahead ? await showAhead(editor, ahead) : { shown: true };
      if (out.shown) ahead = undefined;
      return out;
    },
    async keep() {
      calls.push("keep");
    },
    has: (text: DraftText) => JSON.stringify(text) === JSON.stringify(there),
    isAbout: (e: { thread?: string }) => !!e.thread && e.thread === link.artifactId,
    async useOld(mine: DraftText) {
      calls.push("useOld");
      link.usedWith = mine;
      there = start.old?.text ?? T("");
      return give(mine, { text: there }).text;
    },
    /** What Discard answers; without one, mine goes on as it is. */
    discarded: undefined as ((mine: DraftText) => Promise<DraftText>) | undefined,
    async discardOld(mine: DraftText) {
      calls.push("discardOld");
      if (!link.discarded) return mine;
      return give(mine, {
        text: await link.discarded(mine).catch((e: unknown) => {
          if (e instanceof Waits && e.text) give(mine, { text: e.text });
          throw e;
        }),
      }).text;
    },
    snapshot: (next?: DraftText) => ({ newId: "new1", revision, draftId: revision ? "d1" : undefined, ...(next && { next }) }),
  };
  return link satisfies NoteLink;
}
