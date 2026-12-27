// A new drawing for the note. It goes in on Done; without an answer it waits in this browser, and the note says so.
import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { S } from "@cadenza/strings";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { words } from "../../../app/unsentStore.ts";
import { HOME } from "../../../app/unsentWords.ts";
import { EditorWindow } from "../drawing/EditorWindow.tsx";
import { inNote, onKeptDrawings } from "../drawing/keptInNote.ts";
import { lock } from "../drawing/unsavedDrawings.ts";
import type { Note } from "./useNote.ts";

/** Holds a kept drawing's place among the tabs: the way to give it back, or nothing while another tab has it. */
function claim(name: string): Promise<(() => void) | undefined> {
  if (!navigator.locks) return Promise.resolve(() => undefined);
  return new Promise((got) => {
    const free = lock(name, false, (held) => got(held ? free : undefined));
  });
}

export function useNoteDrawing(note: Note, artifactId: string | undefined, writable: boolean) {
  const app = useServices();
  const source = app.source?.id ?? HOME;
  const { session, view } = note;
  // Every id the note had on this page: its draft's is another one than its own, and a drawing waits under either.
  const ids = useMemo(() => new Set<string>(), [session]); // eslint-disable-line react-hooks/exhaustive-deps -- a new note begins anew
  for (const id of [artifactId, view?.draftId, session?.hold.snapshot().newId]) if (id) ids.add(id);
  const isKept = (key: string) => words.read(source, "drawing", key) !== null;
  const kept = useSyncExternalStore(onKeptDrawings, () => [...ids].map(inNote).find(isKept));

  /** The one time the drawing may go in now. Whoever closes the window or the page takes it back. */
  const turn = useRef<object>(undefined);
  useEffect(() => () => void (turn.current = undefined), [session]);
  const begin = (still = () => true) => {
    const mine = (turn.current = {});
    return async (file: File) => {
      await note.addPictures([file], () => turn.current === mine && still());
      // The drawing is forgotten next, so the text with it has to be here.
      session?.store();
    };
  };

  const [shown, setShown] = useState<{ key: string; insert: (file: File) => Promise<void> }>();
  const close = () => {
    turn.current = undefined;
    setShown(undefined);
  };
  const open = () => {
    const key = kept ?? [...ids].map(inNote)[0];
    if (!key) return;
    const insert = begin();
    setShown({ key, insert: (file) => insert(file).then(close) });
  };

  const start = { title: S.library.newDrawing, resolve: app.resolveFile };
  const putIn = useAction(async (key: string) => {
    const { Session } = await import("../drawing/session.ts");
    const s = new Session(app, { ...start, inline: key, insert: begin(() => isKept(key)) }, () => undefined);
    const free = await claim(s.store.name);
    if (!free) throw new Error(S.drawing.busy);
    try {
      await s.open();
      if (!(await s.save(true))) throw new Error(s.error || (s.offline ? S.drawing.offline : S.drawing.lost));
      note.editor?.focus();
    } finally {
      free();
    }
  });

  const window: ReactNode = shown && (
    <EditorWindow start={{ ...start, inline: shown.key, insert: shown.insert }} denied={!writable} close={close} />
  );
  const strip: ReactNode = kept && !shown && (
    <div className="cz-note-strip" role="group" aria-label={S.drawing.notInNoteLabel}>
      <span role="status">{S.drawing.notInNote}</span>
      {writable && (
        <button type="button" className="cz-link" disabled={putIn.busy} onClick={() => void putIn.run(kept)}>
          {S.drawing.putIn}
        </button>
      )}
      <button type="button" className="cz-link" disabled={putIn.busy} onClick={open}>
        {S.drawing.open}
      </button>
      <ErrorText error={putIn.error} />
    </div>
  );
  return { open, waits: !!kept, window, strip };
}
