// The page the browser tests drive: the editor alone, built the way the web app will build it (lazy parts as
// files of their own), with the theme tokens around it. `window.noteTest` is the editor plus what it reported.
import { themeCss } from "@cadenza/tokens";
import { createNoteEditor } from "../editor.ts";
import type { NoteChange, NoteEditor, NoteSelection, VimMode } from "../types.ts";
import { BYTE_FIXTURES, pictureUrl, sampleDoc } from "./sample.ts";

export interface NoteTest extends NoteEditor {
  changes: NoteChange[];
  selections: NoteSelection[];
  modes: VimMode[];
  commands: string[];
  /** How `applyVersion` calls ended, in the order they ended. */
  applied: boolean[];
  /** Calls `applyVersion` and records how it ends, without waiting. */
  version(next: string, from: string): void;
  /** Milliseconds each typed character took from its input event until the page was laid out again. */
  latencies: number[];
  /** Makes one more picture name known, as attaching a file does. */
  attach(name: string): void;
  /** How many nodes the page has: a long note must not put every line into the page. */
  nodes(): number;
}

declare global {
  interface Window {
    noteTest?: NoteTest;
  }
}

const params = new URLSearchParams(location.search);
const style = document.createElement("style");
style.textContent = themeCss();
document.head.append(style);

function startDoc(): string {
  const doc = params.get("doc") ?? "empty";
  if (doc === "sample") return sampleDoc();
  return BYTE_FIXTURES[doc] ?? "";
}

/** Times every typed character, from its `beforeinput` until the editor took it and the page is laid out. */
function recordLatency(root: HTMLElement, latencies: number[]): void {
  let started = 0;
  root.addEventListener("beforeinput", () => (started = performance.now()), true);
  root.addEventListener(
    "input",
    () => {
      const from = started || performance.now();
      started = 0;
      queueMicrotask(() => {
        void document.body.offsetHeight;
        latencies.push(performance.now() - from);
      });
    },
    true,
  );
}

const parent = document.getElementById("page");
if (!parent) throw new Error("the page has no #page");
const attached = new Set<string>();
const seen = { changes: [] as NoteChange[], selections: [] as NoteSelection[], modes: [] as VimMode[], commands: [] as string[] };
const applied: boolean[] = [];
const latencies: number[] = [];
const editor = createNoteEditor({
  parent,
  text: startDoc(),
  titleLine: params.get("title") === "1",
  readOnly: params.get("readonly") === "1",
  vim: params.get("vim") === "1",
  pictureUrl: (name) => pictureUrl(name) ?? (attached.has(name) ? pictureUrl("plan.svg") : null),
  onChange: (change) => seen.changes.push(change),
  onSelection: (selection) => seen.selections.push(selection),
  onVimMode: (mode) => seen.modes.push(mode),
  onVimCommand: (command) => seen.commands.push(command),
});
recordLatency(parent, latencies);

// The editor's methods live on its class: bind each one, so the tests can call them on this object.
const methods = Object.fromEntries(
  Object.getOwnPropertyNames(Object.getPrototypeOf(editor))
    .filter((name) => name !== "constructor")
    .map((name) => [name, (editor as unknown as Record<string, (...args: unknown[]) => unknown>)[name]?.bind(editor)]),
) as unknown as NoteEditor;

window.noteTest = {
  ...methods,
  ...seen,
  applied,
  latencies,
  version: (next, from) => void editor.applyVersion(next, from).then((ok) => applied.push(ok)),
  attach: (name) => void attached.add(name),
  nodes: () => parent.querySelectorAll("*").length,
};
requestAnimationFrame(() => requestAnimationFrame(() => (document.documentElement.dataset.ready = "1")));
