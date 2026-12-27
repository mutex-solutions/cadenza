/** The offline copy the sync engine keeps in storage: the inbox, recent threads and the cursor. */
import type { ThreadView } from "../api.gen.ts";
import type { KV } from "../storage.ts";
import { CACHE_KEY, deleteSavedCopy } from "./copyKey.ts";
import type { SyncState } from "./types.ts";

export interface SavedCopy {
  v: 1;
  inbox: SyncState["inbox"];
  threads: Record<string, ThreadView>;
  /** Thread ids, most recently opened first. */
  order: string[];
  cursor: number;
}

/** The saved copy, or undefined when there is none or it can't be read. */
async function loadSavedCopy(storage: KV): Promise<SavedCopy | undefined> {
  const saved = await storage.get<SavedCopy>(CACHE_KEY).catch(() => undefined);
  return saved && saved.v === 1 ? saved : undefined;
}

/**
 * The saved threads and their order, under what the screens show already. A thread opened while the copy was read (a
 * tapped notification) may have its answer: the older copy must not undo it, or its screen waits forever.
 */
export function underWhatShows(
  saved: SavedCopy,
  order: readonly string[],
  { threads, unavailable }: Pick<SyncState, "threads" | "unavailable">,
): Pick<SavedCopy, "order" | "threads"> {
  const copied = Object.entries(saved.threads).filter(([id]) => !unavailable[id]);
  return {
    order: [...new Set([...order, ...(saved.order ?? [])])].filter((id) => !unavailable[id]),
    threads: { ...Object.fromEntries(copied), ...threads },
  };
}

/** Writes the saved copy; a failed write only costs the next cold start. */
function writeSavedCopy(storage: KV, copy: SavedCopy): Promise<void> {
  return storage.set(CACHE_KEY, copy).catch(() => undefined);
}

/** What is kept of a state. The change number is the last whose refreshes all succeeded. */
export function savedCopy({ inbox, threads }: SyncState, order: string[], cursor: number): SavedCopy {
  return { v: 1, inbox, threads, order, cursor };
}

/** Reads, writes and drops the saved copy of one engine. */
export class CopyKeeper {
  private timer: ReturnType<typeof setTimeout> | null = null;
  private saving: Promise<void> | null = null;
  /** How many loads are still reading; nothing is written meanwhile, or it would replace what is being read. */
  private reading = 0;
  private deferred = false;

  constructor(
    private storage: KV,
    private copy: () => SavedCopy,
  ) {}

  async load(): Promise<SavedCopy | undefined> {
    this.reading++;
    const saved = await loadSavedCopy(this.storage);
    this.reading--;
    if (!this.reading && this.deferred) this.saveSoon();
    return saved;
  }

  /** Saves once for all changes made in the same moment. */
  saveSoon(): void {
    this.timer ??= setTimeout(() => this.saveNow(), 0);
  }

  saveNow(): void {
    this.cancel();
    this.deferred = this.reading > 0;
    if (this.deferred) return;
    const saving = writeSavedCopy(this.storage, this.copy());
    this.saving = saving;
    void saving.finally(() => {
      if (this.saving === saving) this.saving = null;
    });
  }

  /** Saves what still waits to be saved. */
  finish(): void {
    if (this.timer) this.saveNow();
  }

  /** Deletes the copy, after a save still on its way. */
  async drop(): Promise<void> {
    this.cancel();
    this.deferred = false;
    await this.saving;
    await deleteSavedCopy(this.storage);
  }

  private cancel(): void {
    if (this.timer) clearTimeout(this.timer);
    this.timer = null;
  }
}
