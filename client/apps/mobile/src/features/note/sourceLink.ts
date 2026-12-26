// An open note's hold on its source, as the phone uses it: the source is asked first whether it takes notes. The phone
// remembers that it did, and the server at that address may be an older one by now.
import { NoteHold, whileSignedIn, type DraftText, type NoteHoldState } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { NoteLink } from "../../lib/notes/session";
import { needNotes, TooOldForNotes } from "../../native/notePrefs";
import { randomBytes } from "../../native/randomBytes";

/** A source a note can be sent to. */
export interface LinkSource {
  id: string;
  name: string;
  client: Client;
}

export interface SourceLink extends NoteLink {
  snapshot(next?: Parameters<NoteLink["snapshot"]>[0]): NoteHoldState;
  takeBack(): Promise<boolean>;
  sending(text: DraftText): NoteHoldState;
  shown(): void;
}

/**
 * at: the state a note's file kept, or which note it is. still: whether the person the note is of is signed in all the
 * same (NoteStore.samePerson): the client sends whatever sign-in the source has by then.
 */
export function sourceLink(
  source: LinkSource,
  at: { state: unknown } | { artifactId?: string; draftId?: string; onlyYou?: boolean },
  still: () => boolean,
): SourceLink {
  const client = whileSignedIn(source.client, still);
  const hold = "state" in at ? NoteHold.from(client, at.state as NoteHoldState, randomBytes) : new NoteHold(client, at, randomBytes);
  return {
    get artifactId() {
      return hold.artifactId;
    },
    get version() {
      return hold.version;
    },
    get old() {
      return hold.old;
    },
    snapshot: (next) => hold.snapshot(next),
    isAbout: (e) => hold.isAbout(e),
    show: (editor) => hold.show(editor),
    shown: () => hold.shown(),
    has: (text) => hold.has(text),
    open: (mine) => hold.open(mine),
    async save(mine) {
      await needNotes(source);
      return hold.save(mine);
    },
    async refresh(mine) {
      await needNotes(source);
      return hold.refresh(mine);
    },
    async keep() {
      // An older server doesn't know "keep" and publishes instead, so here an earlier yes is not enough.
      await needNotes(source, true);
      await hold.keep();
    },
    async useOld(mine) {
      await needNotes(source);
      return hold.useOld(mine);
    },
    discardOld: (mine) => hold.discardOld(mine),
    takeBack: () => hold.deleteNew(true),
    sending: (text) => hold.sending(text),
  };
}

/** The source can't take anything now: no answer, a gateway's error, too many requests, or a sign-in that ran out. */
export function sourceAway(e: unknown): boolean {
  if (!(e instanceof ApiError)) return !(e instanceof TooOldForNotes);
  return e.status === 0 || e.status === 401 || e.status === 429 || (e.status >= 502 && e.status <= 504);
}
