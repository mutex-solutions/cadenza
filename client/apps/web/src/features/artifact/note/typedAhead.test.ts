// With the real editor: what was typed before it stood goes in as if it had been typed there.
import { createNoteEditor, type NoteEditor } from "@cadenza/note-editor";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { navigate, renameHere } from "../../../app/router.tsx";
import { pasteClip } from "./pastedText.ts";
import { noTyping, typedAhead } from "./typedAhead.ts";

// A browser tells of a selection later, this DOM in the middle of the editor's own work.
document.addEventListener("selectionchange", (e) => e.stopImmediatePropagation());

let editor: NoteEditor | undefined;
const parent = document.createElement("div");
const field = () => document.querySelector<HTMLTextAreaElement>("body > textarea");
const files = vi.fn();

/** Letters, as the browser writes them where the keyboard is. */
function type(text: string) {
  const at = document.activeElement as HTMLTextAreaElement;
  at.value += text;
}
function press(key: string, more: KeyboardEventInit = {}): boolean {
  return (document.activeElement ?? document.body).dispatchEvent(
    new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...more }),
  );
}
const stand = (text = "Title\nend", vim = false) => {
  document.body.append(parent);
  editor = createNoteEditor({ parent, text, vim });
  editor.select(6);
  return typedAhead().into(editor, vim, files, undefined, (into, clip) => !!pasteClip(into, clip, true));
};

beforeEach(() => {
  navigate("/a/t_1");
  navigate("/a/t_1/edit");
});
afterEach(() => {
  noTyping();
  editor?.destroy();
  editor = undefined;
  parent.remove();
  files.mockClear();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("has the keyboard from the moment a note's address opens, under a name that isn't the editor's", () => {
  expect(document.activeElement).toBe(field());
  expect(field()?.getAttribute("aria-label")).toBe("Note");
  navigate("/a/t_1");
  expect(field()).toBeNull();
});

it("deletes and moves in the note's own text", async () => {
  press("Backspace");
  type("x");
  press("ArrowRight");
  type("y");
  press("Delete");
  await stand();
  expect(editor?.text()).toBe("Titlexeyd");
});

it("keeps the address of a link pasted among what is typed, and ends lines as the note does", async () => {
  const paste = (all: Record<string, string>) => {
    const clipboardData = new DataTransfer();
    for (const [type, words] of Object.entries(all)) clipboardData.setData(type, words);
    field()?.dispatchEvent(new ClipboardEvent("paste", { clipboardData, cancelable: true }));
  };
  type("see ");
  paste({ "text/plain": "a page", "text/html": 'a <a href="https://x.test/p">page</a>' });
  paste({ "text/plain": "\r\nand\r" });
  type("more ");
  await stand();
  expect(editor?.text()).toBe("Title\nsee a [page](https://x.test/p)\nand\nmore end");
});

it("selects all and writes over it, and makes the next words bold", async () => {
  press("a", { ctrlKey: true });
  type("New ");
  press("b", { ctrlKey: true });
  type("words");
  await stand();
  expect(editor?.text()).toBe("New **words**");
});

it("leaves the browser's own keys to it", () => {
  expect(press("s", { ctrlKey: true })).toBe(true);
  expect(press("ArrowLeft", { altKey: true })).toBe(true);
  expect(press("Tab")).toBe(true);
  expect(typedAhead().any()).toBe(false);
});

it("waits for a word being composed, and takes the keys of the input method for no others", async () => {
  type("a ");
  const at = field()!;
  at.dispatchEvent(new CompositionEvent("compositionstart"));
  type("ti");
  press("Enter", { isComposing: true });
  press("Backspace", { keyCode: 229 });
  const stands = stand();
  await new Promise((r) => setTimeout(r));
  expect(editor?.text()).toBe("Title\nend");
  expect(document.activeElement).toBe(at);
  at.value = "a 日本";
  at.dispatchEvent(new CompositionEvent("compositionend"));
  await stands;
  expect(editor?.text()).toBe("Title\na 日本end");
  expect(document.activeElement).not.toBe(at);
  expect(field()).toBeNull();
});

it("gives Vim keys their meaning", async () => {
  type("xihe");
  press("Enter");
  type("y");
  press("Escape");
  type("x");
  await stand(undefined, true);
  expect(editor?.text()).toBe("Title\nhe\nnd");
  expect(editor?.vimMode()).toBe("normal");
});

it("keeps what was typed when the page is left before its file came, unless the person says so", async () => {
  vi.useFakeTimers();
  const ask = vi.fn(() => false);
  vi.stubGlobal("confirm", ask);
  type("words");
  navigate("/a/t_2");
  expect(location.pathname).toBe("/a/t_1/edit");
  await vi.advanceTimersByTimeAsync(2_000);
  expect(ask).toHaveBeenCalledWith("Your changes aren't saved. Leave without them?");
  expect(location.pathname).toBe("/a/t_1/edit");
  expect(field()?.value).toBe("words");
  ask.mockReturnValue(true);
  navigate("/a/t_2");
  await vi.advanceTimersByTimeAsync(2_000);
  expect(location.pathname).toBe("/a/t_2");
  expect(field()).toBeNull();
});

it("asks before the tab closes only while there are words", () => {
  const close = () => !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));
  press("ArrowLeft");
  expect(close()).toBe(false);
  type("words");
  expect(close()).toBe(true);
});

/** What a link to a place on the page does, such as Skip to content. */
function jump() {
  history.pushState(null, "", "#main");
  window.dispatchEvent(new PopStateEvent("popstate"));
}

it("keeps what was typed at a jump inside the page", async () => {
  type("words ");
  jump();
  expect(field()?.value).toBe("words ");
  await stand();
  expect(editor?.text()).toBe("Title\nwords end");
});

it("opens no field at a jump inside the page once the editor stands, also when the note got its address since", async () => {
  await stand();
  jump();
  expect(field()).toBeNull();
  renameHere("/new/d_1");
  jump();
  expect(field()).toBeNull();
});
