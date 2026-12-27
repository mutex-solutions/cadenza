/**
 * @packageDocumentation
 * The full-page note editor both apps write in: live Markdown over the exact text, with checklists, pictures,
 * tables, undo, find and Vim keys. The web app imports it; the phone loads it as one page inside a WebView.
 */
export { createNoteEditor } from "./editor.ts";
export { joinNote, splitNote } from "./note.ts";
export type { NoteChange, NoteEditor, NoteEditorOptions, NoteSelection, PictureSource, VimMode } from "./types.ts";
