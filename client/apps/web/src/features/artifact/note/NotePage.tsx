import { useContext, useEffect, useRef, useState, type ClipboardEvent } from "react";
import type { NoteEditor } from "@cadenza/note-editor";
import { isDrawingFile, notAdded, NoteClosed, noteWaiting, noteStatusWords, showDeleted, tooLong, topLine } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { draftsChanged } from "../../../app/drafts.ts";
import { navigate, PathBase, renameHere } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { HOME } from "../../../app/unsentWords.ts";
import { useAskLeaving } from "../../../app/useAskLeaving.tsx";
import { artifactPath, editPath, NEW_CANVAS_PATH } from "../paths.ts";
import "../artifact.css";
import "./note.css";
import { EarlierDraft } from "./EarlierDraft.tsx";
import { RefusedActions } from "./RefusedActions.tsx";
import { NoteAccess } from "./NoteAccess.tsx";
import { notesVimPref } from "../../../app/notePrefs.ts";
import { NoteVersions } from "./NoteVersions.tsx";
import { useFeature } from "../../../app/useFeature.ts";
import { clipOf, pasteClip, type Paste } from "./pastedText.ts";
import { keepNewNoteHere } from "./newNoteHere.ts";
import { PictureWarning } from "./PictureWarning.tsx";
import { NoteInsert } from "./NoteInsert.tsx";
import { useNoteDrawing } from "./useNoteDrawing.tsx";
import { isWriting } from "./noteSending.ts";
import { undoable } from "./undoDelete.ts";
import { useNote } from "./useNote.ts";
import { SETTLE_MS } from "./typedAhead.ts";
import { useTypedAhead } from "./useTypedAhead.ts";

const STATUS = {
  saved: noteStatusWords.saved,
  saving: noteStatusWords.saving,
  kept: noteStatusWords.inBrowser,
  failed: noteStatusWords.failed,
} as const;

/** Before the editor takes the plain words alone, or a missing plain copy as an empty replacement. Leaves Find alone. */
function pasteText(e: ClipboardEvent, editor: NoteEditor, paste: Paste, nothing: () => void): void {
  if (e.target instanceof HTMLInputElement) return;
  const clip = clipOf(e.clipboardData);
  const done = clip && paste(editor, clip);
  if (done) e.preventDefault();
  if (done === "nothing") nothing();
}

/** unnamed: what is written has no address yet, and will get this id. */
function useAddress(address: string | false | undefined, unnamed: string | false | undefined) {
  useEffect(() => {
    if (address && address !== location.pathname) renameHere(address);
    if (unnamed) keepNewNoteHere(unnamed);
  }, [address, unnamed]);
}

/**
 * A note: one page to write on. It saves itself and the server keeps its versions, so there is nothing to publish;
 * what an agent or another device changes meanwhile comes in around the caret.
 */
export default function NotePage({ id, draftId }: { id?: string; draftId?: string }) {
  const base = useContext(PathBase);
  const { client, source, toaster } = useServices();
  const leaveTo = useRef<string>("/");
  const saving = useRef<{ leave(): Promise<void> }>(undefined);
  // What was typed is sent and kept before the page goes, whatever shows next.
  const leave = () => {
    void saving.current?.leave();
    navigate(leaveTo.current);
  };
  const note = useNote(id, draftId, leave);
  saving.current = note.session;
  // A writing link still opens the artifact for a viewer. A draft that lost access stays here to copy.
  useEffect(() => {
    if (id && note.phase === "load-error" && note.error instanceof NoteClosed && note.error.viewOnly) {
      toaster.show(note.error.message);
      navigate(base + artifactPath(id), { replace: true });
    }
  }, [base, id, note.error, note.phase, toaster]);
  const { view, session, editor, owner } = note;
  const vim = notesVimPref.use();
  useEffect(() => void editor?.setVim(vim), [editor, vim]);
  const drawings = useFeature("drawings");
  const pictures = useAction((files: File[]) =>
    note.addPictures(files).catch((e: unknown) => {
      throw notAdded(e, files, !navigator.onLine);
    }),
  );
  // Pictures pasted or dropped onto the page go in at the caret.
  const accepts = (f: File) => (isDrawingFile(f) ? drawings : f.type.startsWith("image/"));
  const paste: Paste = (into, clip) => pasteClip(into, clip, !owner);
  const typed = useTypedAhead(note, vim, (files) => files.some(accepts) && void pictures.run(files.filter(accepts)), paste);
  // Words wait for an editor that may still come. A note that is closed to you has none to come.
  const comes = () => !!typed.current?.any() && !note.locked() && !(note.error instanceof NoteClosed);
  const leaving = useAskLeaving({
    loses: () => !!typed.current?.any() || (session?.wouldLose() ?? false),
    waits: () => (comes() ? SETTLE_MS : 0),
    again: async () => {
      if (comes()) {
        if (note.phase === "load-error") note.reload();
        await typed.current?.settles();
      }
      await saving.current?.leave();
    },
    why: S.leaving.browser,
    text: () => (typed.current?.any() ? typed.current.text() : (editor?.text() ?? "")),
  });
  const closed = view?.error instanceof NoteClosed ? view.error : undefined;
  // Closed to you altogether, the reason below says all there is.
  const whose = owner && ((!closed && !view?.needsSave) || closed?.viewOnly) && topLine({ owner, role: closed ? "view" : "edit" });
  const artifactId = view ? view.artifactId : id;
  const back = artifactId && (!closed || closed.viewOnly);
  leaveTo.current = back ? base + artifactPath(artifactId) : "/";
  // The address follows a new note, so a reload opens it and not an empty page. So does the text of a note that was
  // deleted elsewhere: it goes on as a new one.
  const address = artifactId
    ? artifactId !== id && base + editPath(artifactId)
    : view?.draftId && `${base}${NEW_CANVAS_PATH}/${encodeURIComponent(view.draftId)}`;
  useAddress(address, view && !artifactId && !view.draftId && view.status !== "saved" && session?.hold.ownId);
  const [opened, setVersions] = useState<number | "list">();
  const blocked = closed || view?.needsSave;
  const versions = blocked ? undefined : opened;
  const [oldShown, setOldShown] = useState(false);
  const old = useAction(async (use: boolean) => {
    await (use ? session?.useOld() : session?.discardOld());
    setOldShown(false);
  });
  const remove = useAction(async () => {
    const gone = await session?.deleteNew();
    if (!gone) return;
    navigate("/");
    const { title, body, files } = gone.text;
    if (!title.trim() && !body.trim() && !files.length) return toaster.show("Deleted");
    showDeleted(undoable(client, source?.id ?? HOME, gone), (text, undo) => toaster.show(text, undo), draftsChanged);
  });
  const throwAway = () => {
    const undo = session?.throwAway();
    toaster.show(S.member.wordsDeleted, undo);
    navigate(closed?.viewOnly ? leaveTo.current : "/");
  };
  const ready = note.phase === "ready";
  const waits = !!view?.old;
  // Nothing was written yet, so nothing is saved.
  const blank = view?.status === "saved" && !artifactId && !view.draftId;
  // A server that is away is tried again by itself. What it refused, say a title that is too long, needs the person.
  const waiting = owner && isWriting(view?.error);
  const refused = !waiting && !!view?.error && !(view.error instanceof ApiError && view.error.offline);
  const long = refused && tooLong(view.error);
  const tools = ready && !waits && !versions && !blocked;

  const drawing = useNoteDrawing(note, artifactId, tools);

  const dropped = (list: FileList | undefined, stop: () => void) => {
    const files = [...(list ?? [])].filter(accepts);
    if (!files.length || !tools) return;
    stop();
    void pictures.run(files);
  };

  return (
    <div className="cz-editor cz-note-page">
      <header className="cz-art-nav">
        <button type="button" className="cz-link" onClick={leave}>
          ‹ {back ? "Back" : "Library"}
        </button>
        <span className="cz-mid" />
        {ready && !blocked && view && artifactId && view.version > 0 && (
          <NoteVersions.Line artifactId={artifactId} owner={owner} version={view.version} onOpen={() => setVersions("list")} />
        )}
        {ready &&
          view &&
          !blank &&
          (view.status === "failed" && !blocked && !waiting && !long ? (
            <button type="button" className="cz-link cz-note-status" onClick={() => void session?.flush().catch(() => undefined)}>
              {STATUS.failed}
            </button>
          ) : (
            <span className="cz-note-status" role="status" data-space={owner && !blocked ? STATUS.kept : undefined}>
              <span>
                {view.needsSave || long
                  ? S.member.notSaved
                  : waiting
                    ? STATUS.kept
                    : drawing.waits && view.status === "saved"
                      ? S.drawing.dirty
                      : STATUS[view.status]}
              </span>
            </span>
          ))}
        {!!pictures.error && !versions && <PictureWarning error={pictures.error} />}
      </header>
      <div className="cz-col">
        {/* The title is the text's first line, which the editor doesn't make a heading. Somebody else's isn't yours to change. */}
        {ready && <h1 className={owner ? undefined : "sr-only"}>{note.title.trim() || S.libraryLater.untitledCanvas}</h1>}
        {note.phase === "loading" && <p className="cz-hint">Loading…</p>}
        {note.phase === "load-error" && (
          <p className="cz-hint" role="alert">
            Couldn't open this note.{" "}
            <button type="button" className="cz-link" onClick={note.reload}>
              Try again
            </button>
          </p>
        )}
        <ErrorText error={note.phase === "load-error" ? note.error : null} />
        {ready && whose && (
          <p className="cz-note-access">
            <Icon name="people" size={16} />
            <span>
              <b>{whose.whose}</b>
              {"\u00a0· "}
              {whose.may}
            </span>
          </p>
        )}
        {ready && view && !owner && !view.deleted && (
          <NoteAccess
            title={note.title.trim() || S.libraryLater.untitledCanvas}
            artifactId={artifactId}
            version={view.version}
            session={session}
            onDelete={!artifactId ? () => void (remove.busy || remove.run()) : undefined}
          />
        )}
        {ready && !blocked && !versions && view?.strip && (
          <p className="cz-note-strip" role="status">
            {view.strip.text}{" "}
            {view.strip.action && (
              <button type="button" className="cz-link" onClick={() => setVersions(view.strip?.version)}>
                {view.strip.action}
              </button>
            )}
            <button type="button" className="cz-link" onClick={() => session?.hideStrip()}>
              OK
            </button>
          </p>
        )}
        {ready && view?.old && <EarlierDraft old={view.old} shown={oldShown} show={() => setOldShown(true)} choice={old} />}
        {versions && artifactId && (
          <NoteVersions
            artifactId={artifactId}
            owner={owner}
            show={versions}
            onClose={() => setVersions(undefined)}
            before={async () => session?.saved()}
            after={() => {
              session?.hideStrip();
              session?.heard();
            }}
          />
        )}
        {leaving.question}
        {drawing.window}
        {ready && !waits && !versions && drawing.strip}
        {tools && (
          <NoteInsert
            note={note}
            drawings={drawings}
            busy={pictures.busy}
            draw={drawing.open}
            pick={(files) => void pictures.run(files.filter(accepts))}
          />
        )}
        {waiting && (
          <p className="cz-hint" role="status">
            {noteWaiting(owner)}
          </p>
        )}
        <ErrorText error={long || (refused ? view.error : null)} />
        {closed?.viewOnly && view?.needsSave && <p className="cz-hint">{S.member.wordsToCopy}</p>}
        {view?.needsSave && (
          <RefusedActions
            text={() => editor?.text() ?? ""}
            discard={throwAway}
            save={() => void session?.saveRefused().catch(() => undefined)}
          />
        )}
        <ErrorText error={remove.error} />
        <div
          ref={note.host}
          className="cz-note-text"
          hidden={!ready || !!versions}
          onPasteCapture={(e) => tools && editor && pasteText(e, editor, paste, () => toaster.show("No text to paste."))}
          onPaste={(e) => dropped(e.clipboardData.files, () => e.preventDefault())}
          onDragOver={(e) => {
            if (drawings && e.dataTransfer.types.includes("Files")) e.preventDefault();
          }}
          onDrop={(e) => dropped(e.dataTransfer.files, () => e.preventDefault())}
        />
        {ready && note.vimMode !== "off" && (
          <p className="cz-note-vim" aria-live="polite">
            -- {note.vimMode.toUpperCase()} --
          </p>
        )}
      </div>
    </div>
  );
}
