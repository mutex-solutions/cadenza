// The keys for moving, selecting and deleting that every platform knows: the standard list of
// @codemirror/commands, without the ones made for code (indenting by syntax, brackets, comments), which mean
// nothing in prose and would take keys the note needs.
import * as c from "@codemirror/commands";
import type { KeyBinding } from "@codemirror/view";

const MAC_EXTRA: readonly KeyBinding[] = [
  { mac: "Ctrl-b", run: c.cursorCharLeft, shift: c.selectCharLeft },
  { mac: "Ctrl-f", run: c.cursorCharRight, shift: c.selectCharRight },
  { mac: "Ctrl-p", run: c.cursorLineUp, shift: c.selectLineUp },
  { mac: "Ctrl-n", run: c.cursorLineDown, shift: c.selectLineDown },
  { mac: "Ctrl-a", run: c.cursorLineStart, shift: c.selectLineStart },
  { mac: "Ctrl-e", run: c.cursorLineEnd, shift: c.selectLineEnd },
  { mac: "Ctrl-d", run: c.deleteCharForward },
  { mac: "Ctrl-h", run: c.deleteCharBackward },
  { mac: "Ctrl-k", run: c.deleteToLineEnd },
  { mac: "Ctrl-Alt-h", run: c.deleteGroupBackward },
  { mac: "Ctrl-o", run: c.splitLine },
  { mac: "Ctrl-t", run: c.transposeChars },
  { mac: "Ctrl-v", run: c.cursorPageDown },
];

export const moveKeys: readonly KeyBinding[] = [
  { key: "ArrowLeft", run: c.cursorCharLeft, shift: c.selectCharLeft, preventDefault: true },
  { key: "Mod-ArrowLeft", mac: "Alt-ArrowLeft", run: c.cursorGroupLeft, shift: c.selectGroupLeft, preventDefault: true },
  { mac: "Cmd-ArrowLeft", run: c.cursorLineBoundaryLeft, shift: c.selectLineBoundaryLeft, preventDefault: true },
  { key: "ArrowRight", run: c.cursorCharRight, shift: c.selectCharRight, preventDefault: true },
  { key: "Mod-ArrowRight", mac: "Alt-ArrowRight", run: c.cursorGroupRight, shift: c.selectGroupRight, preventDefault: true },
  { mac: "Cmd-ArrowRight", run: c.cursorLineBoundaryRight, shift: c.selectLineBoundaryRight, preventDefault: true },
  { key: "ArrowUp", run: c.cursorLineUp, shift: c.selectLineUp, preventDefault: true },
  { mac: "Cmd-ArrowUp", run: c.cursorDocStart, shift: c.selectDocStart },
  { mac: "Ctrl-ArrowUp", run: c.cursorPageUp, shift: c.selectPageUp },
  { key: "ArrowDown", run: c.cursorLineDown, shift: c.selectLineDown, preventDefault: true },
  { mac: "Cmd-ArrowDown", run: c.cursorDocEnd, shift: c.selectDocEnd },
  { mac: "Ctrl-ArrowDown", run: c.cursorPageDown, shift: c.selectPageDown },
  { key: "PageUp", run: c.cursorPageUp, shift: c.selectPageUp },
  { key: "PageDown", run: c.cursorPageDown, shift: c.selectPageDown },
  { key: "Home", run: c.cursorLineBoundaryBackward, shift: c.selectLineBoundaryBackward, preventDefault: true },
  { key: "Mod-Home", run: c.cursorDocStart, shift: c.selectDocStart },
  { key: "End", run: c.cursorLineBoundaryForward, shift: c.selectLineBoundaryForward, preventDefault: true },
  { key: "Mod-End", run: c.cursorDocEnd, shift: c.selectDocEnd },
  { key: "Enter", run: c.insertNewlineKeepIndent, shift: c.insertNewlineKeepIndent },
  { key: "Mod-a", run: c.selectAll },
  { key: "Backspace", run: c.deleteCharBackward, shift: c.deleteCharBackward, preventDefault: true },
  { key: "Delete", run: c.deleteCharForward, preventDefault: true },
  { key: "Mod-Backspace", mac: "Alt-Backspace", run: c.deleteGroupBackward, preventDefault: true },
  { key: "Mod-Delete", mac: "Alt-Delete", run: c.deleteGroupForward, preventDefault: true },
  { mac: "Mod-Backspace", run: c.deleteLineBoundaryBackward, preventDefault: true },
  { mac: "Mod-Delete", run: c.deleteLineBoundaryForward, preventDefault: true },
  { key: "Alt-ArrowUp", run: c.moveLineUp },
  { key: "Alt-ArrowDown", run: c.moveLineDown },
  ...MAC_EXTRA,
];
