import { history, redo, undo } from "@codemirror/commands";
import { EditorState, type Transaction } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { versionChange } from "./apply.ts";

/** A state and the commands that change it, without a page: enough to follow text, caret and undo. */
function page(doc: string, caret: number, head = caret) {
  let state = EditorState.create({ doc, selection: { anchor: caret, head }, extensions: [EditorState.lineSeparator.of("\n"), history()] });
  const dispatch = (tr: Transaction): void => void (state = tr.state);
  return {
    text: () => state.sliceDoc(),
    caret: () => state.selection.main.head,
    selected: () => state.sliceDoc(state.selection.main.from, state.selection.main.to),
    anchor: () => state.selection.main.anchor,
    type: (text: string) => dispatch(state.update(state.replaceSelection(text), { userEvent: "input.type" })),
    version: (next: string) => dispatch(state.update(versionChange(state, next))),
    undo: () => undo({ state, dispatch }),
    redo: () => redo({ state, dispatch }),
  };
}

describe("another version of the note", () => {
  it("changes other lines and leaves the caret in its sentence", () => {
    const p = page("one\nmy sentence\nthree", 7);
    p.version("ONE and more\nmy sentence\nthree\nfour");
    expect(p.text()).toBe("ONE and more\nmy sentence\nthree\nfour");
    expect(p.text().slice(0, p.caret())).toBe("ONE and more\nmy ");
  });

  it("keeps a caret at the start of its line on that line when lines come in above it", () => {
    const p = page("one\nmine", 4);
    p.version("one\nnew\nnewer\nmine");
    expect(p.text().slice(p.caret())).toBe("mine");
  });

  it("keeps a caret at the end of the page where it is when lines come in below it", () => {
    const p = page("one\n", 4);
    p.version("one\n\nmore");
    expect(p.caret()).toBe(4);
  });

  it("is not a step of undo: undo takes back what was typed here, and only that", () => {
    const p = page("one\ntwo", 7);
    p.type(" typed");
    p.version("ONE\ntwo typed\nthree");
    expect(p.undo()).toBe(true);
    expect(p.text()).toBe("ONE\ntwo\nthree");
    expect(p.undo()).toBe(false);
    expect(p.redo()).toBe(true);
    expect(p.text()).toBe("ONE\ntwo typed\nthree");
  });

  it("keeps undo working when the other version changed the very line that was typed in", () => {
    const p = page("hello", 5);
    p.type(" world");
    p.version("well, hello world");
    p.undo();
    expect(p.text()).toBe("well, hello");
  });

  it("that changed the line on both sides of what was typed keeps the caret in it, and undo takes back only that", () => {
    const p = page("left  right", 5);
    p.type("mine");
    p.version("LEFT mine RIGHT");
    expect(p.caret()).toBe(9);
    p.undo();
    expect(p.text()).toBe("LEFT  RIGHT");
  });

  it("never makes a selection grow over words that came in beside it, whichever way it was made", () => {
    for (const [anchor, head] of [
      [6, 11],
      [11, 6],
    ] as const) {
      const p = page("hello world", anchor, head);
      p.version("hello new world, all");
      expect(p.selected()).toBe("world");
      expect(p.anchor() < p.caret()).toBe(anchor < head);
      p.type("everyone");
      expect(p.text()).toBe("hello new everyone, all");
    }
  });

  it("that replaced the selected words leaves nothing else selected", () => {
    const p = page("one abcdef three", 6, 8);
    p.version("one xy three");
    expect(p.selected()).toBe("");
    p.type("!");
    expect(p.text()).toContain("xy");
  });

  it("can be told apart from typing", () => {
    const state = EditorState.create({ doc: "a" });
    const tr = state.update(versionChange(state, "b"));
    expect(tr.isUserEvent("input")).toBe(false);
    expect(tr.docChanged).toBe(true);
  });
});
