import { PlainError } from "@cadenza/app-transport";
import { useEffect, useState } from "react";
import { sourceWords, deleteDraft, draftRowText, renameDraft, showDeleted, type Deleted, type DraftText } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { deleteNote, noteBusy, renameNote } from "../../lib/notes/remove";
import { PHONE } from "../../lib/notes/store";
import { randomBytes } from "../../native/randomBytes";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { MenuSheet } from "../../ui/MenuSheet";
import { deleteUnsavedCanvas } from "../canvas/deleteUnsavedCanvas";
import { canvasSaved } from "../canvas/unsavedCanvases";
import { MoveNoteSheet } from "../note/NoteSheets";
import { notes } from "../note/notes";
import { openNotes } from "../note/openNotes";
import { sourceAway, sourceLink } from "../note/sourceLink";
import { useMoveNote } from "../note/useMoveNote";
import { RenameSheet } from "./RenameSheet";

/** What a row at the top of the library is of. */
export type Written =
  /** A note with a file on this phone. closed: words in somebody else's note that it doesn't take any more. */
  | { kind: "note"; key: string; closed?: boolean }
  /** A draft on its source. */
  | { kind: "draft"; id: string; updatedAt: number }
  /** Text of a canvas that was not saved yet; id: the draft it goes on from. */
  | { kind: "unsaved"; id?: string };

/** The row that was held, and what is open for it. */
export interface Held {
  /** The source's id, or the phone itself. */
  place: string;
  title: string;
  /** The name to change; empty when the title is made from the text. */
  name: string;
  of: Written;
  open: () => void;
  show: "menu" | "rename" | "move" | "delete";
}

/** Asks before Delete: what goes, and from where. */
function question({ of, place, title }: Held, source: string): { title: string; message: string } {
  if (of.kind === "draft") return { title: draftRowText.deleteTitle(title), message: draftRowText.deleteMessage };
  if (of.kind === "unsaved") {
    const saved = of.id ? ` What ${source} has of this draft goes too.` : "";
    return { title: draftRowText.deleteTitle(title), message: `Its text is only on this phone and not saved yet.${saved}` };
  }
  if (of.closed)
    return {
      title: "Delete my text?",
      message: "Only your unsent text on this phone will be deleted. The original note stays as it is.",
    };
  return {
    title: "Delete this note?",
    message:
      place === PHONE
        ? "It is only on this phone. Its history is deleted too."
        : `Its text waits on this phone and will not be sent. What ${source} may already have of it goes too.`,
  };
}

/** What the menu of a held row does, by what the row is of. */
function useWritten() {
  const { sources } = useShell();
  const noteAt = (place: string) => ({ store: notes.of(place), open: (key: string) => openNotes.has(place, key) });

  /** Of a note that waits for its source, or of one of this phone only. */
  function removeNote(place: string, key: string, title: string): Promise<Deleted> {
    const at = noteAt(place);
    const conn = sources.conns[place];
    if (place === PHONE || !conn) return deleteNote(key, title, at);
    const still = at.store.samePerson();
    const name = sourceWords(sources.list, conn.source);
    const link = { id: place, name, client: conn.client };
    return deleteNote(key, title, {
      ...at,
      source: {
        name,
        hold: (state) => sourceLink(link, { state }, still),
        anew: (text: DraftText) => sourceLink(link, { onlyYou: true }, still).snapshot(text),
        away: sourceAway,
      },
      back: () => openNotes.waits(place),
    });
  }

  /** A draft of the source, with the copy of it this phone has from when it was open. */
  async function removeDraft(place: string, row: { id: string; title: string; updated_at: number }): Promise<Deleted> {
    const conn = sources.conns[place];
    if (!conn) throw new PlainError("This source is no longer on this phone.");
    const { store, open } = noteAt(place);
    const copy = await store.find({ draftId: row.id });
    if (copy && (copy.unsent || open(copy.key) || store.busy(copy.key))) throw new PlainError(noteBusy);
    const deleted = await deleteDraft(conn.client, row, randomBytes);
    if (copy) await store.removeKept(copy);
    await conn.drafts.gone(row.id);
    return deleted;
  }

  return {
    async remove({ of, place, title }: Held): Promise<Deleted> {
      if (of.kind === "note") return removeNote(place, of.key, title);
      if (of.kind === "draft") return removeDraft(place, { id: of.id, title, updated_at: of.updatedAt });
      const conn = sources.conns[place];
      if (!conn) throw new PlainError("This source is no longer on this phone.");
      const deleted = await deleteUnsavedCanvas(place, conn.client, of.id, title);
      if (of.id) await conn.drafts.gone(of.id);
      return deleted;
    },
    /** Gives the undo. */
    async rename({ of, place, name: before }: Held, name: string): Promise<() => Promise<unknown>> {
      if (of.kind === "note") return renameNote(of.key, name, { ...noteAt(place), now: Date.now });
      const client = sources.conns[place]?.client;
      if (!client || of.kind !== "draft") throw new PlainError("This source is no longer on this phone.");
      const named = await renameDraft(client, { id: of.id, title: before, updated_at: of.updatedAt }, name);
      return () => renameDraft(client, named, before);
    },
  };
}

/**
 * The menu of a held row at the top of the library, and what it opens. Archive isn't there: only what is in a source's
 * library can be archived, and none of these is yet.
 */
export function DraftSheets(props: { held: Held | null; onShow: (held: Held | null) => void }) {
  const { sources, toast } = useShell();
  const { held, onShow } = props;
  const { remove, rename } = useWritten();
  const moveNote = useMoveNote();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => setError(""), [held]);
  const close = () => onShow(null);
  const to = (show: Held["show"]) => () => held && onShow({ ...held, show });

  /** Runs what a sheet asks for, and closes it. When it can't be, the sheet stays and says why. */
  async function run<T>(f: () => Promise<T>, done: (out: T) => void) {
    setBusy(true);
    setError("");
    try {
      const out = await f();
      close();
      done(out);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
      // Also after a refusal: the row may be out of date.
      canvasSaved();
    }
  }

  const { of, place = PHONE } = held ?? {};
  const note = of?.kind === "note" ? of : undefined;
  const current = sources.conns[place]?.source;
  const ask = held ? question(held, current ? sourceWords(sources.list, current) : "the source") : undefined;
  return (
    <>
      <MenuSheet
        visible={held?.show === "menu"}
        title={held?.title ?? ""}
        onClose={close}
        testID="row-menu"
        items={
          held
            ? [
                { icon: "pen", testID: "row-open", label: "Open", hint: "Keep writing", run: held.open },
                of?.kind !== "unsaved" && !note?.closed && { icon: "canvas", testID: "row-rename", label: "Rename", run: to("rename") },
                note && place === PHONE && { icon: "upload", testID: "row-move", label: "Move to a source", run: to("move") },
                { icon: "bin", danger: true, testID: "row-delete", label: "Delete", run: to("delete") },
              ]
            : []
        }
      />
      <RenameSheet
        visible={held?.show === "rename"}
        name={held?.name ?? ""}
        busy={busy}
        error={error}
        onClose={close}
        onSave={(name) =>
          held &&
          void run(
            () => rename(held, name),
            (undo) => toast("Renamed", () => void undo().then(canvasSaved, (e: unknown) => toast(errorText(e)))),
          )
        }
      />
      <MoveNoteSheet
        visible={held?.show === "move"}
        onClose={close}
        onMove={async (source, onlyYou) => {
          if (!note) return;
          if (openNotes.has(PHONE, note.key) || notes.of(PHONE).busy(note.key)) throw new PlainError(noteBusy);
          const said = await moveNote(note.key, { place: source, onlyYou });
          close();
          toast(said);
          canvasSaved();
        }}
      />
      <ConfirmSheet
        visible={held?.show === "delete"}
        title={ask?.title ?? ""}
        message={ask?.message ?? ""}
        confirmLabel="Delete"
        cancelLabel="Keep"
        danger
        busy={busy}
        error={error}
        onConfirm={() =>
          held &&
          void run(
            () => remove(held),
            (deleted) => showDeleted(deleted, toast, canvasSaved),
          )
        }
        onCancel={close}
      />
    </>
  );
}
