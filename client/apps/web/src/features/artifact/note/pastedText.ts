// What a paste puts into a note where the plain words alone would leave something out: the address of a link, or
// everything, when a program copies only HTML.
import type { NoteEditor } from "@cadenza/note-editor";
import { firstLine, onlyShown, read, withLinks } from "./pastedHtml.ts";

/** Beside plain words, HTML longer than this is not read: they go in alone, at once. */
const MAX_HTML = 2_000_000;

/** HTML on the clipboard, and the plain words beside it if there are any. */
export interface Clip {
  html: string;
  plain?: string;
}

/** Puts a clip in at the caret. */
export type Paste = (editor: NoteEditor, clip: Clip) => boolean | "nothing";

/** Files, links on their own, and cells of a spreadsheet keep their normal paste handlers. */
export function clipOf(data: DataTransfer): Clip | undefined {
  if (data.files.length || data.types.includes("text/uri-list")) return undefined;
  const html = data.getData("text/html");
  const words = data.getData("text/plain");
  // WebKit on Linux names no types after a copy with the keys, and still has the data.
  if (!html && !data.types.includes("text/html")) return undefined;
  if (!words && !data.types.includes("text/plain")) return { html };
  if (Math.max(html.length, words.length) > MAX_HTML) return undefined;
  if (/<google-sheets-html-origin|<meta[^<>]+content=["']?Excel\.Sheet/i.test(html)) return undefined;
  return { html, plain: words.replace(/\r\n?/g, "\n") };
}

/** A template's content stays inert: no picture loads and no script runs. */
function contentOf({ html, plain }: Clip): DocumentFragment {
  const template = document.createElement("template");
  template.innerHTML = html;
  onlyShown(template.content, plain !== undefined);
  return template.content;
}

/** The words alone. */
export const wordsOf = (html: string): string => read(contentOf({ html }));

/** Whether a block of code is open after these lines. */
function inCode(lines: string[]): boolean {
  let fence = "";
  for (const line of lines) {
    const mark = /^ {0,3}(`{3,}|~{3,})/.exec(line)?.[1] ?? "";
    if (!fence) fence = mark;
    else if (mark.startsWith(fence)) fence = "";
  }
  return !!fence;
}

/**
 * Puts it in at the caret. False when the plain words are the editor's to
 * paste, "nothing" when there are no words. In the title and in code nothing is Markdown.
 */
export function pasteClip(editor: NoteEditor, clip: Clip, titled: boolean): boolean | "nothing" {
  const { plain } = clip;
  const { from, to } = editor.selection();
  const lines = editor.text().slice(0, from).split("\n");
  const before = lines.pop() ?? "";
  const title = titled && !lines.length;
  const code = inCode(titled ? lines.slice(1) : lines);
  if (code && plain !== undefined) return false;
  const root = contentOf(clip);
  let text: string;
  if (plain === undefined) text = read(root, !code);
  else text = withLinks(plain, root, title ? firstLine(plain).length : 0);
  if (text === plain) return false;
  if (!text) return "nothing";
  const block = /^\| /;
  if (!code) {
    if (block.test(text)) text = (title ? "\n" : before.trim() ? "\n\n" : "") + text;
    else if (title && plain === undefined) text = firstLine(read(root)) + text.slice(firstLine(text).length);
    if (block.test(text.trimEnd().split("\n").at(-1) ?? ""))
      text = text.trimEnd() + (firstLine(editor.text().slice(to)).trim() ? "\n\n" : "\n");
  }
  editor.insert(text);
  return true;
}
