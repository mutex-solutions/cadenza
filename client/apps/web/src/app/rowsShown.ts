// The rows the library page showed last, by source, so that leaving an artifact that is gone leads to its neighbour.
import type { LibraryStore } from "@cadenza/app-state/web";

const shown = new WeakMap<LibraryStore, readonly { id: string }[]>();

export function rowsShown(library: LibraryStore, rows: readonly { id: string }[]): void {
  shown.set(library, rows);
}

/** The row after this one on the library page, or the one before the last. */
export function rowBeside(library: LibraryStore, id: string): string | undefined {
  const rows = shown.get(library) ?? [];
  const at = rows.findIndex((r) => r.id === id);
  return at < 0 ? undefined : (rows[at + 1] ?? rows[at - 1])?.id;
}
