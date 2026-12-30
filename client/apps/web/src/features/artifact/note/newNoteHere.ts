// Which note a page at New note is writing, kept with the page in the browser's history: a reload, and Back to it, open that
// note and not another empty one. New note pressed once more is a page of its own.

/** The id the note gets with its first save. */
export function newNoteHere(): string | undefined {
  const id = (history.state as { note?: unknown } | null)?.note;
  return typeof id === "string" ? id : undefined;
}

export function keepNewNoteHere(note: string): void {
  if (newNoteHere() !== note) history.replaceState({ ...(history.state as object | null), note }, "");
}
