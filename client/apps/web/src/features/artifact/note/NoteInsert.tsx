// Note tools keep the selection in the editor.
import { useRef } from "react";
import { S } from "@cadenza/strings";
import { useOpeningClick } from "@cadenza/ui-web";
import { BlockButton } from "../../../app/BlockButton.tsx";
import type { Note } from "./useNote.ts";

export function NoteInsert({
  note,
  drawings,
  busy,
  draw,
  pick,
}: {
  note: Note;
  drawings: boolean;
  busy: boolean;
  draw: () => void;
  pick: (files: File[]) => void;
}) {
  const picker = useRef<HTMLInputElement>(null);
  const { editor } = note;
  /** The next word belongs in the text: a button keeps the focus, and with it the keys, in most browsers. */
  const step = (command: "undo" | "redo" | "insertChecklist" | "toggleTick" | "insertTable") => {
    editor?.[command]();
    editor?.focus();
  };
  // Checklist becomes Tick, and Tick Untick, under the pointer: the second click of a double click presses neither.
  useOpeningClick(note.task === "open");
  useOpeningClick(note.task === "done");
  return (
    <div className="cz-ed-tools" role="toolbar" aria-label="Insert">
      <button type="button" disabled={!note.canUndo} onClick={() => step("undo")}>
        Undo
      </button>
      <button type="button" disabled={!note.canRedo} onClick={() => step("redo")}>
        Redo
      </button>
      {!note.owner && <BlockButton id={note.view?.artifactId} insert={note.addBlock} inserted={() => editor?.focus()} />}
      <button type="button" disabled={busy} onClick={() => picker.current?.click()}>
        Picture
      </button>
      {drawings && (
        <button type="button" disabled={busy} onClick={draw}>
          {S.libraryLater.newDrawing}
        </button>
      )}
      <button type="button" className="cz-ed-tick" onClick={() => step(note.task ? "toggleTick" : "insertChecklist")}>
        {note.task === "open" ? "Tick" : note.task === "done" ? "Untick" : "Checklist"}
      </button>
      <button type="button" onClick={() => step("insertTable")}>
        Table
      </button>
      <button type="button" onClick={() => void editor?.openFind()}>
        Find
      </button>
      <input
        ref={picker}
        type="file"
        accept={drawings ? "image/*,.excalidraw" : "image/*"}
        multiple
        hidden
        aria-label="Choose pictures"
        onChange={(e) => {
          const files = [...(e.target.files ?? [])];
          e.target.value = "";
          pick(files);
        }}
      />
    </div>
  );
}
