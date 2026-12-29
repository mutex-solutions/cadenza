// The Recently viewed list of one device, kept on a shelf the app gives (localStorage, the phone's store).
import { forgetRecent, keptTitle, parseRecent, rememberOpened, serializeRecent, type RecentEntry, type RecentOpen } from "./recent.ts";

/** Where the list is kept, as text. */
export interface RecentShelf {
  read(): string | null | Promise<string | null>;
  write(raw: string): void | Promise<void>;
}

export interface RecentState {
  entries: RecentEntry[];
  /** The library shows Recently viewed instead of the library itself. */
  showing: boolean;
}

/** Remembers what this device opened; every change is saved at once. */
export class RecentStore {
  private state: RecentState = { entries: [], showing: false };
  private readonly listeners = new Set<() => void>();
  private loaded = false;
  private readonly goneBeforeLoad: { source: string; id: string }[] = [];

  constructor(private readonly o: { shelf: RecentShelf; now?: () => number }) {}

  getState = (): RecentState => this.state;

  subscribe = (f: () => void): (() => void) => {
    this.listeners.add(f);
    return () => this.listeners.delete(f);
  };

  /** Reads the saved list; what was opened before it arrived stays on top. Call it again when another tab saved. */
  async load(): Promise<void> {
    let raw: string | null = null;
    try {
      raw = await this.o.shelf.read();
    } catch {
      // Unreadable: start from what is in memory.
    }
    let entries = parseRecent(raw);
    const gone = this.goneBeforeLoad.splice(0);
    for (const { source, id } of gone) entries = entries.filter((e) => e.source !== source || e.id !== id);
    const early = this.loaded ? [] : this.state.entries;
    for (const e of [...early].reverse()) entries = rememberOpened(entries, e);
    this.loaded = true;
    if (early.length || gone.length) this.save(entries);
    else this.set({ entries });
  }

  /** Something was opened just now. */
  opened(e: RecentOpen): void {
    this.save(rememberOpened(this.state.entries, { ...e, openedAt: (this.o.now ?? Date.now)() }));
  }

  /** Names an entry once its title is known (a link opened before it was), without moving it. */
  retitle(url: string, name: string): void {
    const title = keptTitle(name);
    if (!title || !this.state.entries.some((e) => e.url === url && e.title !== title)) return;
    this.save(this.state.entries.map((e) => (e.url === url ? { ...e, title } : e)));
  }

  /** The source confirmed an artifact is gone. Another source may use the same id. */
  gone(source: string, id: string): void {
    if (!this.loaded) this.goneBeforeLoad.push({ source, id });
    const entry = this.state.entries.find((e) => e.source === source && e.id === id);
    if (entry) this.remove(entry.url);
  }

  /** Clear one. */
  remove(url: string): void {
    this.save(forgetRecent(this.state.entries, url));
  }

  /** Clear all. */
  clear(): void {
    this.save([]);
  }

  /** Undo: puts back a list as it was. */
  restore(entries: RecentEntry[]): void {
    this.save(entries);
  }

  show(on: boolean): void {
    if (on !== this.state.showing) this.set({ showing: on });
  }

  private save(entries: RecentEntry[]): void {
    this.set({ entries });
    // Before the saved list is read, writing would lose it; load() saves the merged list.
    if (!this.loaded) return;
    void Promise.resolve()
      .then(() => this.o.shelf.write(serializeRecent(entries)))
      .catch(() => undefined); // not saved: it holds until the app restarts
  }

  private set(patch: Partial<RecentState>): void {
    this.state = { ...this.state, ...patch };
    for (const f of this.listeners) f();
  }
}
