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

/** The files of one open note, over time. */
export class NoteFiles {
  /** Files the text has named since the note was opened. */
  private readonly named = new Set<string>();

  /** The files that go with body, out of all this editor holds. */
  of(files: FileRef[], body: string): FileRef[] {
    const now = targets(body);
    for (const f of files) if (now.has(f.name)) this.named.add(f.name);
    return files.filter((f) => now.has(f.name) || !this.named.has(f.name));
  }
}
