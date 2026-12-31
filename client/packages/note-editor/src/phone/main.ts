// The editor's page inside the phone's WebView. It holds the editor and nothing else: no network, no login
// token, no content but the note's text and the pictures the app names. See bridge.ts for the messages.
import { THEME_ATTRS } from "@cadenza/tokens/look";
import { EditorView } from "@codemirror/view";
import { createNoteEditor } from "../editor.ts";
import type { NoteEditor } from "../types.ts";
import { changesBetween } from "../version.ts";
import {
  type PageAction,
  type PageFont,
  type PageLook,
  type ToHost,
  type ToPage,
  fontFaceCss,
  fromHardwareKeyboard,
  readToPage,
  rootSize,
} from "./bridge.ts";
import { caretStays } from "./caretStays.ts";

declare global {
  interface Window {
    ReactNativeWebView?: { postMessage(message: string): void };
    CadenzaNoteEditor?: { receive(message: unknown): void };
  }
}

const send = (message: ToHost): void => window.ReactNativeWebView?.postMessage(JSON.stringify(message));
const NAME = /^[a-z0-9-]{1,40}$/;

function setLook(look: PageLook): void {
  const root = document.documentElement;
  root.setAttribute(THEME_ATTRS.mode, look.mode === "dark" ? "dark" : "light");
  for (const key of ["style", "scheme", "font"] as const) {
    const value = look[key];
    if (value && NAME.test(value)) root.setAttribute(THEME_ATTRS[key], value);
    else root.removeAttribute(THEME_ATTRS[key]);
  }
  root.style.fontSize = rootSize(look.scale);
}

function setFonts(fonts: PageFont[]): void {
  const id = "cz-fonts";
  const style = document.getElementById(id) ?? document.head.appendChild(Object.assign(document.createElement("style"), { id }));
  style.textContent = fontFaceCss(fonts);
}

class Page {
  private editor: NoteEditor | null = null;
  private stopCaret?: () => void;
  private sent = "";
  private count = 0;
  private mentions?: { names: Record<string, string>; pattern: RegExp };
  private pictures: Record<string, string> = {};

  private open(message: Extract<ToPage, { type: "open" }>): void {
    // The count goes on, so a late "apply" made for the note before can never fit this one.
    if (this.editor) {
      this.stopCaret?.();
      this.editor.destroy();
      this.pictures = {};
      this.count++;
    }
    this.pictures = message.pictures ?? this.pictures;
    this.sent = message.text;
    this.editor = createNoteEditor({
      parent: document.body,
      text: message.text,
      titleLine: message.titleLine,
      readOnly: message.readOnly,
      vim: message.vim,
      mentions: () => this.mentions,
      onMention: (handle) => send({ type: "mention", handle }),
      pictureUrl: (name) => (Object.hasOwn(this.pictures, name) ? (this.pictures[name] ?? null) : null),
      onChange: (change) => this.changed(change.fromVersion, change.composing),
      onSelection: (selection) => send({ type: "selection", selection }),
      onVimMode: (mode) => send({ type: "vimMode", mode }),
      onVimCommand: (command) => send({ type: "vimCommand", command }),
    });
    const view = message.caretStays ? EditorView.findFromDOM(document.body) : null;
    this.stopCaret = view ? caretStays(view) : undefined;
    send({ type: "text", count: this.count, text: message.text });
  }

  private changed(fromVersion: boolean, composing: boolean): void {
    const text = this.editor?.text() ?? "";
    const changes = changesBetween(this.sent, text);
    this.sent = text;
    this.count++;
    send({ type: "change", count: this.count, changes, length: text.length, fromVersion, composing });
  }

  private apply(editor: NoteEditor, message: Extract<ToPage, { type: "apply" }>): void {
    const done = (applied: boolean): void => send({ type: "applied", id: message.id, applied });
    if (message.count !== this.count) done(false);
    else void editor.applyVersion(message.text, editor.text()).then(done);
  }

  private act(editor: NoteEditor, action: PageAction): void {
    const actions: Record<PageAction, () => unknown> = {
      undo: () => editor.undo(),
      redo: () => editor.redo(),
      tick: () => editor.toggleTick(),
      checklist: () => editor.insertChecklist(),
      table: () => editor.insertTable(),
      bold: () => editor.bold(),
      italic: () => editor.italic(),
      find: () => editor.openFind(),
      focus: () => editor.focus(),
    };
    if (Object.hasOwn(actions, action)) actions[action]();
  }

  receive(value: unknown): void {
    const message = readToPage(value);
    if (!message) return;
    if (message.type === "look") return setLook(message.look);
    if (message.type === "fonts") return setFonts(message.fonts);
    if (message.type === "open") return this.open(message);
    if (message.type === "pictures") this.pictures = message.urls;
    if (message.type === "mentions")
      this.mentions = Object.keys(message.names).length ? { names: message.names, pattern: new RegExp(message.pattern, "gu") } : undefined;
    const editor = this.editor;
    if (!editor) return;
    switch (message.type) {
      case "mentions":
        return editor.refreshMentions?.();
      case "pictures":
        return editor.refreshPictures();
      case "apply":
        return this.apply(editor, message);
      case "readOnly":
        return editor.setReadOnly(message.on);
      case "vim":
        return void editor.setVim(message.on);
      case "select":
        return editor.select(message.from, message.to);
      case "insert":
        return editor.insert(message.text);
      case "picture":
        return editor.insertPicture(message.name, message.description);
      case "do":
        return this.act(editor, message.action);
      case "text":
        return send({ type: "text", count: this.count, text: editor.text() });
    }
  }
}

const page = new Page();
window.CadenzaNoteEditor = { receive: (message) => page.receive(message) };
const onKey = (event: KeyboardEvent): void => {
  if (!fromHardwareKeyboard(event)) return;
  window.removeEventListener("keydown", onKey, true);
  send({ type: "hardwareKeyboard" });
};
window.addEventListener("keydown", onKey, true);
send({ type: "ready" });
