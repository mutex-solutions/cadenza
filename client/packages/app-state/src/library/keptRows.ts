// The last unfiltered pages, including stars below them, for a browser that opens without its server.
import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import type { LibraryView } from "./view.ts";

/** The rows a browser keeps, for when the app opens without its server. */
export interface KeptRows {
  items: LibraryItem[];
  starred: LibraryItem[];
  counts?: LibraryCounts;
}

export interface LibraryKeeper {
  load(): Promise<KeptRows | undefined>;
  /** Called as the server is asked: gives what keeps that answer, for whoever is signed in now. */
  keeping(): (rows: KeptRows) => void;
}

/** Count each saved artifact once. A page knows more about its rows than the separate request for stars. */
export function offlineCounts({ items, starred, counts }: KeptRows): LibraryCounts {
  const rows = [...new Map([...starred, ...items].map((i) => [i.id, i])).values()];
  const count = (all: LibraryItem[]) => ({ total: all.length, matching: all.length, needs_you: all.filter((i) => i.needs_you).length });
  const groups = (by: "client" | "author") =>
    (counts?.[`${by}s`] ?? []).flatMap((g) => {
      const group = rows.filter((i) => i.groups[by] === g.key);
      return group.length ? [{ ...g, ...count(group) }] : [];
    });
  const made = rows.flatMap((i) => (i.groups.author === "agents" ? i.agent : []));
  return {
    ...count(rows),
    starred: rows.filter((i) => i.starred).length,
    clients: groups("client"),
    authors: groups("author"),
    // Rows kept from an older server don't say that it knows its agents.
    ...(counts?.agents && { agents: [...new Set(made)].sort() }),
  } as LibraryCounts;
}

/** A removal can happen under a filter. Edit the unfiltered copy, never replace it with the filtered view. */
export class BrowserRows {
  private last?: { rows: KeptRows; save: (rows: KeptRows) => void };

  constructor(private readonly kept: LibraryKeeper) {}

  keeping() {
    const save = this.kept.keeping();
    return ({ pages, starred, counts }: LibraryView) => {
      const rows = { items: pages.slice(0, 200), starred, counts };
      this.last = { rows, save };
      save(rows);
    };
  }

  async removed(id: string): Promise<void> {
    if (!this.last) {
      const save = this.kept.keeping();
      const rows = await this.kept.load();
      if (!rows) return;
      this.last ??= { rows, save };
    }
    const { rows, save } = this.last;
    const keep = (i: LibraryItem) => i.id !== id;
    this.last.rows = { ...rows, items: rows.items.filter(keep), starred: rows.starred.filter(keep) };
    save(this.last.rows);
  }
}
