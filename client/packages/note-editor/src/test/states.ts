// What the unit tests share: an editor's state without a page, and random numbers that are the same on every run.
import { history } from "@codemirror/commands";
import { EditorState, type TransactionSpec } from "@codemirror/state";
import { noteConfig } from "../config.ts";
import { fences } from "../fences.ts";
import { lastPress } from "../marks.ts";

interface Page {
  titleLine?: boolean;
  readOnly?: boolean;
  announce?: (sentence: string) => void;
}

/** A state of the text with a caret, or a selection from `anchor` to `head`. */
export function stateOf(doc: string, anchor: number, head = anchor, page: Page = {}): EditorState {
  const { titleLine = false, readOnly = false, announce = () => undefined } = page;
  return EditorState.create({
    doc,
    selection: { anchor, head },
    extensions: [
      EditorState.lineSeparator.of("\n"),
      EditorState.readOnly.of(readOnly),
      history(),
      fences,
      lastPress,
      noteConfig.of({ titleLine, pictureUrl: () => null, announce }),
    ],
  });
}

/** A state from a text in which `sign` marks the caret, or two of them a selection. */
export function at(marked: string, page: Page = {}, sign = "|"): EditorState {
  const anchor = marked.indexOf(sign);
  const head = marked.lastIndexOf(sign);
  return stateOf(marked.replaceAll(sign, ""), anchor, head === anchor ? anchor : head - 1, page);
}

/** The text with the caret, or both ends of the selection, marked by `sign`. */
export function shown(state: EditorState, sign = "|"): string {
  const { from, to, empty } = state.selection.main;
  const text = state.sliceDoc();
  return `${text.slice(0, from)}${sign}${empty ? "" : text.slice(from, to) + sign}${text.slice(to)}`;
}

/** The text after a change, with "|" where the caret ended up. */
export function after(state: EditorState, spec: TransactionSpec | null): string {
  return spec ? shown(state.update(spec).state) : "nothing";
}

/** The same numbers on every run (mulberry32). */
export function numbers(seed: number) {
  let a = seed;
  return (below: number): number => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return Math.floor((((t ^ (t >>> 14)) >>> 0) / 4294967296) * below);
  };
}
