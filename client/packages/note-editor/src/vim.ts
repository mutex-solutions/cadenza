// Vim keys, loaded only when switched on. Adds three things to the Vim package: outside insert mode nothing a
// keyboard composes reaches the text, ":w" and ":q" go to the page around the editor, and Escape stays here.
import { type Extension } from "@codemirror/state";
import { EditorView, ViewPlugin } from "@codemirror/view";
import { Vim, getCM, vim } from "@replit/codemirror-vim";

type VimModeName = "insert" | "normal" | "visual" | "replace";
type VimCommand = "save" | "leave";

interface Hooks {
  onMode: (mode: VimModeName) => void;
  onCommand: (command: VimCommand) => void;
}

const hooks = new WeakMap<EditorView, Hooks>();
const EX: readonly [string, string, readonly VimCommand[]][] = [
  ["write", "w", ["save"]],
  ["quit", "q", ["leave"]],
  ["wq", "wq", ["save", "leave"]],
  ["xit", "x", ["save", "leave"]],
];
let exDefined = false;

/** The commands belong to the one Vim of the page; each call finds the editor it was typed in. */
function defineEx(): void {
  if (exDefined) return;
  exDefined = true;
  for (const [name, short, commands] of EX) {
    Vim.defineEx(name, short, (cm: { cm6: EditorView }) => {
      for (const command of commands) hooks.get(cm.cm6)?.onCommand(command);
    });
  }
}

const typing = (view: EditorView): boolean => getCM(view)?.state.vim?.insertMode !== false;

/**
 * In normal and visual mode the text changes only through commands. A keyboard that composes (Telex, any IME,
 * most on-screen keyboards) writes into the page directly; the Vim package takes a single letter of it as a
 * command and lets the rest through. This takes the rest and drops it.
 */
const noComposedText = EditorView.inputHandler.of((view) => !typing(view));

/** Escape always means Vim here, never "leave the page" to the app around the editor. */
const escapeStays = EditorView.domEventHandlers({
  keydown(event) {
    if (event.key === "Escape") event.stopPropagation();
    return false;
  },
});

export function vimKeys(to: Hooks): Extension {
  defineEx();
  const watch = ViewPlugin.define((view) => {
    hooks.set(view, to);
    const changed = (change: { mode: VimModeName }): void => to.onMode(change.mode);
    getCM(view)?.on("vim-mode-change", changed);
    to.onMode("normal");
    return {
      destroy() {
        getCM(view)?.off("vim-mode-change", changed);
        hooks.delete(view);
      },
    };
  });
  return [vim(), noComposedText, escapeStays, watch];
}
