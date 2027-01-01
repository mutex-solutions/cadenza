// An open note's hold on its source, as the phone uses it: the source is asked first whether it takes notes. The phone
// remembers that it did, and the server at that address may be an older one by now.
import { NoteClosed, NoteHold, noteOwner, NoteWaits, whileSignedIn, type DraftText, type NoteHoldState } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { NoteLink } from "../../lib/notes/sessionState";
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
  takeBack: NoteHold["takeBack"];
  sending(text: DraftText): NoteHoldState;
  shown(): void;
}

/**
 * at: the state a note's file kept, or which note it is. still: whether the person the note is of is signed in all the
 * same (NoteStore.samePerson): the client sends whatever sign-in the source has by then. unseen: no page shows the note.
 */
export function sourceLink(
  source: LinkSource,
  at: { state: unknown } | { artifactId?: string; draftId?: string; onlyYou?: boolean },
  still: () => boolean,
  unseen = false,
): SourceLink {
  const client = whileSignedIn(source.client, still);
  let hold = "state" in at ? NoteHold.from(client, at.state as NoteHoldState, randomBytes) : new NoteHold(client, at, randomBytes);
  hold.unseen = unseen;
  // Whose note it is decides how it is saved, so it is known before anything is; its file says so afterwards.
  let known = "state" in at || !at.artifactId;
  const whose = async () => {
    if (known || "state" in at || !at.artifactId) return;
    const member = await noteOwner(client, at.artifactId);
    if (member) hold = new NoteHold(client, { ...at, member }, randomBytes);
    known = true;
  };
  return {
    get artifactId() {
      return hold.artifactId;
    },
    get owner() {
      return hold.owner;
    },
    get startsOnlyYou() {
      return hold.startsOnlyYou;
    },
    get version() {
      return hold.version;
    },
    get old() {
      return hold.old;
    },
    checkAccess: () => hold.checkAccess(),
    snapshot: (next) => hold.snapshot(next),
    isAbout: (e) => hold.isAbout(e),
    show: (editor) => hold.show(editor),
    shown: () => hold.shown(),
    seen: (version) => void hold.told.add(version),
    has: (text) => hold.has(text),
    async open(mine) {
      await whose();
      return hold.open(mine);
    },
    async save(mine) {
      await needNotes(source);
      await whose();
      return hold.save(mine);
    },
    async refresh(mine, send) {
      await needNotes(source);
      await whose();
      return hold.refresh(mine, send);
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
    takeBack: () => hold.takeBack(),
    sending: (text) => hold.sending(text),
  };
}

/** Its owner no longer shares the note. */
export const noteClosed = (e: unknown) => e instanceof NoteClosed && (e.viewOnly ? "view" : true);

/** Its owner writes in the note now, so the save is refused until their text is a version. */
export const ownerWrites = (e: unknown): boolean => e instanceof ApiError && e.reason === "writing";

/** The source can't take anything now: no answer, a gateway's error, too many requests, or a sign-in that ran out. */
export function sourceAway(e: unknown): boolean {
  if (!(e instanceof ApiError)) return !(e instanceof TooOldForNotes || e instanceof NoteWaits) && !noteClosed(e);
  return e.status === 0 || e.status === 401 || e.status === 429 || (e.status >= 502 && e.status <= 504);
}
