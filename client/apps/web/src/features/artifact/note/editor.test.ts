// The real editor inside a browser page, including the extensions it loads on demand.
import { afterEach, expect, it } from "vitest";
import { mentionPattern } from "@cadenza/app-state";
import { createNoteEditor, type NoteEditor, type NoteEditorOptions } from "@cadenza/note-editor";

let editor: NoteEditor;
const parent = document.createElement("div");
function open(text: string, options: Partial<NoteEditorOptions> = {}) {
  document.body.append(parent);
  editor = createNoteEditor({ parent, text, ...options });
}
afterEach(() => {
  editor.destroy();
  parent.remove();
});

it("opens Find above the note", async () => {
  open("The note");
  await editor.openFind();
  expect(parent.querySelector(".cm-panels-top .cm-search")).not.toBeNull();
});

it("marks a name inside italics without the underscores", () => {
  open("Ask _@mai_ today", { mentions: () => ({ names: { mai: "in" }, pattern: new RegExp(mentionPattern, "gu") }) });
  expect(parent.querySelector(".md-mention")?.textContent).toBe("@mai");
});

it("shows the picture when it arrives without another keystroke", () => {
  let url: string | null = null;
  open("Plan\n![Map](map.png)", { pictureUrl: () => url });
  expect(parent.querySelector("img")).toBeNull();
  url = "data:image/png;base64,YQ==";
  editor.refreshPictures();
  expect(parent.querySelector('img[alt="Map"]')?.getAttribute("src")).toBe(url);
});

it("inserts a keyboard's multiline suggestion at the caret in one undo step", () => {
  open("First ");
  editor.select(6);
  parent
    .querySelector(".cm-content")!
    .dispatchEvent(new InputEvent("beforeinput", { bubbles: true, cancelable: true, inputType: "insertText", data: "line\nSecond" }));
  expect(editor.text()).toBe("First line\nSecond");
  editor.undo();
  expect(editor.text()).toBe("First ");
});
