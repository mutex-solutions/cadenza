import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import { AppState } from "react-native";
import { isGone, mergeNote, noteWaiting, NoteWaits, tooLong, type DraftText } from "@cadenza/app-state";
import { errorLine, type Client, type SyncEngine } from "@cadenza/app-transport";
import { joinNote, splitNote } from "@cadenza/note-editor/phone";
import { NoteSession } from "../../lib/notes/session";
import type { SessionState } from "../../lib/notes/sessionState";
import { newNoteKey, PHONE } from "../../lib/notes/store";
import { notePrefs } from "../../native/notePrefs";
import { randomBytes } from "../../native/randomBytes";
import type { NoteEditorHandle } from "./NoteEditorView";
import { notes } from "./notes";
import { openNotes } from "./openNotes";
import { noteClosed, ownerWrites, sourceAway, sourceLink } from "./sourceLink";

/** Which note to open: nothing for a new one. */
export interface NoteAt {
  /** A source's id, or the phone itself. */
  place: string;
  /** The note's file on this phone, for one the server doesn't know yet. */
  noteKey?: string;
  artifactId?: string;
  draftId?: string;
}

/** The source as an open note needs it; absent for a note of this phone only. */
export interface NoteSource {
  id: string;
  name: string;
  client: Client;
  sync: SyncEngine;
}

/** The title is the text's first line, except in somebody else's note: there it is theirs, and stands over the text. */
const textOf = (typed: string, { text, owner }: SessionState): DraftText => ({
  ...(owner ? { title: text.title, body: typed } : splitNote(typed)),
  files: text.files,
});
const joined = (t: DraftText, owner: SessionState["owner"]) => (owner ? t.body : joinNote(t.title, t.body));

/** Opens the note's file and its hold on the source, and makes the session that keeps both. */
async function makeSession(
  at: NoteAt,
  source: NoteSource | undefined,
  editor: RefObject<NoteEditorHandle | null>,
  onChange: (s: SessionState) => void,
): Promise<{ session: NoteSession; key: string }> {
  const store = notes.of(at.place);
  const still = store.samePerson();
  const record = (at.noteKey ? await store.get(at.noteKey) : undefined) ?? (await store.find(at).catch(() => undefined));
  const key = record?.key ?? at.noteKey ?? newNoteKey(randomBytes);
  const resumed = !!record?.state && !!source;
  const link = !source
    ? undefined
    : resumed
      ? sourceLink(source, { state: record.state }, still)
      : sourceLink(
          source,
          {
            artifactId: at.artifactId,
            draftId: at.draftId,
            onlyYou: !at.artifactId ? (await notePrefs.start()) === "owner" : undefined,
          },
          still,
        );
  const session = new NoteSession({
    store,
    key,
    link,
    record,
    resumed,
    apply: async (next, from) => (await editor.current?.apply(joined(next, link?.owner), joined(from, link?.owner))) ?? false,
    merge: mergeNote,
    waits: (e) => (e instanceof NoteWaits ? e : undefined),
    deleted: isGone,
    closed: noteClosed,
    writing: ownerWrites,
    away: sourceAway,
    errorText: (e) => (ownerWrites(e) && link?.owner ? noteWaiting(link.owner) : tooLong(e) || errorLine(e)),
    tooLong: (e) => !!tooLong(e),
    now: Date.now,
    setTimer: (f, ms) => setTimeout(f, ms),
    clearTimer: (t) => clearTimeout(t as ReturnType<typeof setTimeout>),
    onChange,
  });
  return { session, key };
}

type SessionRef = RefObject<NoteSession | undefined>;

/** The app goes away: the text is on the phone before the system may close it. Back again, what waits is tried. */
function useAppAway(session: SessionRef): void {
  useEffect(() => {
    let away = false;
    const sub = AppState.addEventListener("change", (s) => {
      // What comes while the app is away is not seen until it is back.
      if (s !== "active" && !away) session.current?.seen();
      away = s !== "active";
      if (away) void session.current?.keep();
      else if (session.current?.state.owner) session.current.changed();
      else session.current?.retry(true);
    });
    return () => sub.remove();
  }, [session]);
}

/** What happens on the source: an agent's version, another device, or the source being back. */
function useSourceChanges(sync: SyncEngine | undefined, session: SessionRef): void {
  useEffect(() => {
    if (!sync) return undefined;
    let wasOffline = sync.getState().connection === "offline";
    const stopState = sync.subscribe(() => {
      const offline = sync.getState().connection === "offline";
      if (wasOffline && !offline) session.current?.retry(true);
      wasOffline = offline;
    });
    const stopEvents = sync.onChange((e) => {
      // Without an event the app was away and caught up.
      if (!e) {
        session.current?.retry(true);
        session.current?.changed();
      } else if (session.current?.isAbout(e)) session.current.changed();
    });
    return () => {
      stopState();
      stopEvents();
    };
  }, [sync, session]);
}

/**
 * One open note: its text is written to the phone first and sent to its source when that can be reached; what
 * arrives from there comes into the editor around the typing. `left` hears when the note was left with text the
 * phone could not write.
 */
export function useNote(
  at: NoteAt,
  source: NoteSource | undefined,
  editor: RefObject<NoteEditorHandle | null>,
  left: (e: unknown) => void,
) {
  const [state, setState] = useState<SessionState>();
  const session = useRef<NoteSession>(undefined);
  const key = useRef<string>(undefined);
  const hear = useRef(left);
  hear.current = left;

  useEffect(() => {
    let live = true;
    let made: NoteSession | undefined;
    void makeSession(at, source, editor, (s) => live && setState(s)).then((m) => {
      if (!live) return;
      made = m.session;
      key.current = m.key;
      session.current = made;
      openNotes.add(at.place, m.key);
      void made.start();
    });
    return () => {
      live = false;
      session.current = undefined;
      // Still the page's own until it wrote its file: the outbox takes over from what is on the phone.
      void made
        ?.leave()
        .catch((e: unknown) => hear.current(e))
        .finally(() => {
          const state = made?.state;
          if (key.current) openNotes.remove(at.place, key.current, !!state && !state.closed && state.status !== "saved");
        });
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- one note per screen: the page gives each note its own
  }, []);
  useAppAway(session);
  useSourceChanges(source?.sync, session);

  const typed = useCallback((text: string) => session.current?.typed(textOf(text, session.current.state)), []);
  const setFiles = useCallback((next: DraftText["files"]) => {
    const s = session.current;
    if (s) s.typed({ ...s.state.text, files: next });
  }, []);

  return {
    state,
    local: at.place === PHONE,
    /** The note's file on this phone. */
    key,
    /** The text the editor opens with; undefined until there is one. */
    opening: state?.loaded ? joined(state.text, state.owner) : undefined,
    files: state?.text.files ?? [],
    typed,
    setFiles,
    session,
  };
}
