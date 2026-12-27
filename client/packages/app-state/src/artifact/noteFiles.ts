// Which files of a note go with its text. A picture whose place in the text was deleted must not go on to agents, though
// Undo may bring it back; a file the text never named was attached on purpose, and stays.
import type { FileRef } from "@cadenza/app-transport/api";

/** What the pictures and links of a Markdown text point at, as written and as a file name. */
function targets(body: string): Set<string> {
  const out = new Set<string>();
  for (const m of body.matchAll(/\]\(\s*(?:<([^>\n]*)>|((?:[^\s()]|\([^\s()]*\))+))/g)) {
    const at = m[1] ?? m[2] ?? "";
    out.add(at);
    try {
      out.add(decodeURIComponent(at));
    } catch {
      // A bare "%": only as it is written.
    }
  }
  return out;
}

/** The browser need not know a drawing file’s MIME type. */
export function isDrawingFile(file: Pick<FileRef, "name">): boolean {
  return /\.excalidraw$/i.test(file.name);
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
