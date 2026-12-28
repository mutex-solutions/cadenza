// Which files of a note go with its text. A picture whose place in the text was deleted must not go on to agents, though
// Undo may bring it back; a file the text never named was attached on purpose, and stays.
import type { FileRef } from "@cadenza/app-transport/api";
import { nextOf } from "./nextOf.ts";

/** What the pictures and links of a Markdown text point at, as written and as a file name. */
function targets(body: string): Set<string> {
  const out = new Set<string>();
  const start = /\]\(\s*/g;
  const plain = /(?:[^\s()]|\([^\s()]*\))+/y;
  const close = nextOf(body, /[>\n]/g);
  while (start.exec(body)) {
    const from = start.lastIndex;
    const end = body[from] === "<" ? close(from) : -1;
    const pointed = body[end] === ">";
    plain.lastIndex = from;
    if (!pointed && !plain.test(body)) continue;
    start.lastIndex = pointed ? end + 1 : plain.lastIndex;
    const at = pointed ? body.slice(from + 1, end) : body.slice(from, plain.lastIndex);
    out.add(at);
    try {
      out.add(decodeURIComponent(at));
    } catch {
      // A bare "%": only as it is written.
    }
  }
  return out;
}

/** A file with a drawing's shapes. The browser need not know its MIME type, but a picture with such a name is none. */
export function isDrawingFile(file: Pick<FileRef, "name" | "type">): boolean {
  return /\.excalidraw$/i.test(file.name) && !file.type.startsWith("image/");
}

/** A note keeps its drawing and an ordinary picture named after the source bytes. */
export function drawingPicture(files: readonly FileRef[], scene: FileRef): FileRef | undefined {
  if (!isDrawingFile(scene)) return;
  const stem = `drawing-${scene.sha256}`;
  return files.find((f) => f.type.startsWith("image/") && (f.name === `${stem}.png` || f.name === `${stem}.webp`));
}

/** Whether body has a place for the drawing of this name, by the name or by what files has under it. */
export function drawingPlaced(name: string, files: readonly FileRef[], body: string): boolean {
  const now = targets(body);
  return now.has(name) || files.some((f) => f.name === name && now.has(`cadenza-file:${f.sha256}`));
}

/** The files of one open note, over time. */
export class NoteFiles {
  /** Files the text has named since the note was opened. */
  private readonly named = new Set<string>();

  /** The files that go with body, out of all this editor holds. */
  of(files: FileRef[], body: string): FileRef[] {
    const now = targets(body);
    for (const f of files) {
      if (!now.has(f.name) && !(isDrawingFile(f) && now.has(`cadenza-file:${f.sha256}`))) continue;
      now.add(f.name);
      this.named.add(f.name);
      const picture = drawingPicture(files, f);
      if (picture) {
        now.add(picture.name);
        this.named.add(picture.name);
      }
    }
    return files.filter((f) => now.has(f.name) || !this.named.has(f.name));
  }
}
