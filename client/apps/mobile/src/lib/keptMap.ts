// Values by source and key that outlast the app: in memory to read at once, and written behind to the secure store,
// which device backups leave out. They go when the person leaves the source.
import { PlainError } from "@cadenza/app-transport";
import type { SecureStoreLike } from "./session";
import { signInKey } from "./storeKeys";

/** The id of the sign-in the values in store were written under: an entry beside them says it. */
function byOf(text: string | null): unknown {
  try {
    const list = JSON.parse(text ?? "[]") as unknown;
    return Array.isArray(list) ? list.map((entry: { by?: unknown } | null) => entry?.by).find(Boolean) : undefined;
  } catch {
    return undefined;
  }
}

export class KeptMap<T> {
  private readonly sources = new Map<string, Map<string, T>>();
  private readonly listeners = new Set<() => void>();
  private shelf: SecureStoreLike | undefined;
  /** The last write of each source, so they land in order; and the sources that changed since it started. */
  private readonly writing = new Map<string, Promise<void>>();
  private readonly waiting = new Set<string>();
  /** The sources whose last write failed. */
  private readonly failed = new Set<string>();
  /** The sources whose words are in store and could not be read, or nobody can say whose they are. */
  private readonly unread = new Set<string>();
  /** The next try at reading those, shared by all who ask meanwhile. */
  private readonly trying = new Map<string, Promise<void>>();
  /** Goes up when a source is forgotten: what was under way for it then brings nothing back. */
  private readonly forgotten = new Map<string, number>();

  /** parse reads one saved value back; undefined drops it. */
  constructor(
    private readonly keyOf: (source: string) => string,
    private readonly parse: (value: unknown) => T | undefined,
  ) {}

  get(source: string, key: string): T | undefined {
    this.tryAgain(source);
    return this.sources.get(source)?.get(key);
  }

  all(source: string): [string, T][] {
    this.tryAgain(source);
    return [...(this.sources.get(source) ?? [])];
  }

  /** Without a value the key goes. */
  set(source: string, key: string, value: T | undefined): void {
    const of = this.sources.get(source) ?? new Map<string, T>();
    this.sources.set(source, of);
    if (value !== undefined) of.set(key, value);
    else if (!of.delete(key)) return;
    this.save(source);
    this.changed();
  }

  /** Changes each time the source is forgotten. */
  mark(source: string): number {
    return this.forgotten.get(source) ?? 0;
  }

  /** Resolves once the phone has none of it, or can't delete it. */
  async forget(source: string): Promise<void> {
    this.forgotten.set(source, this.mark(source) + 1);
    this.unread.delete(source);
    const had = this.sources.delete(source);
    this.save(source);
    if (had) this.changed();
    await this.writing.get(source);
  }

  /** Resolves once what the source holds now is in store; fails when the phone couldn't write it. */
  async saved(source: string): Promise<void> {
    await this.writing.get(source);
    if (this.failed.has(source)) throw new PlainError("Couldn't save on this phone. Free up some space and try again.");
  }

  /** Brings back what was kept for a source before the app closed, and keeps it in store from now on. */
  async load(store: SecureStoreLike, source: string): Promise<void> {
    this.shelf = store;
    const at = this.mark(source);
    const text = await store.getItemAsync(this.keyOf(source)).catch(() => undefined);
    if (this.mark(source) !== at) return;
    if (text === undefined) return void this.unread.add(source);
    const by = byOf(text);
    const signIn = by && (await this.signIn(source));
    if (this.mark(source) !== at) return;
    if (by && !signIn) return void this.unread.add(source);
    this.unread.delete(source);
    // Another sign-in's words are not read. They stay until this one's are written there, or the person signs out.
    const saved = by && by !== signIn ? [] : this.read(text);
    // What was written since the app opened is newer.
    const newer = this.sources.get(source);
    if (!saved.length && !newer) return;
    this.sources.set(source, new Map([...saved, ...(newer ?? [])]));
    if (newer) this.save(source);
    this.changed();
  }

  /** Whether everything kept for the source is here; what could not be read before is tried again. */
  async readable(source: string): Promise<boolean> {
    await this.tryAgain(source);
    return !this.unread.has(source);
  }

  private tryAgain(source: string): Promise<void> | undefined {
    if (!this.shelf || !this.unread.has(source)) return undefined;
    const now = this.trying.get(source) ?? this.load(this.shelf, source).finally(() => this.trying.delete(source));
    this.trying.set(source, now);
    return now;
  }

  readonly subscribe = (f: () => void): (() => void) => {
    this.listeners.add(f);
    return () => void this.listeners.delete(f);
  };

  private changed(): void {
    for (const f of this.listeners) f();
  }

  /** The sign-in the source has now; nothing when that isn't known, and then words that name one are not read. */
  private async signIn(source: string): Promise<string | undefined> {
    return (await this.shelf?.getItemAsync(signInKey(source)).catch(() => undefined)) ?? undefined;
  }

  /** Nothing when the text can't be read. */
  private read(text: string | null): [string, T][] {
    try {
      const list = JSON.parse(text ?? "[]") as unknown;
      if (!Array.isArray(list)) return [];
      return list.flatMap((entry): [string, T][] => {
        if (!Array.isArray(entry) || typeof entry[0] !== "string") return [];
        const value = this.parse(entry[1]);
        return value === undefined ? [] : [[entry[0], value]];
      });
    } catch {
      return [];
    }
  }

  private async write(source: string): Promise<void> {
    this.waiting.delete(source);
    // Written over, words that could not be read would be lost.
    if (!(await this.readable(source))) throw new Error("the phone couldn't read what was kept");
    const by = await this.signIn(source);
    const all = this.all(source);
    if (all.length) await this.shelf?.setItemAsync(this.keyOf(source), JSON.stringify([...(by ? [{ by }] : []), ...all]));
    else await this.shelf?.deleteItemAsync(this.keyOf(source));
  }

  /** Writes a source down: one write at a time, and what changes meanwhile goes with the next one. */
  private save(source: string): void {
    if (!this.shelf || this.waiting.has(source)) return;
    this.waiting.add(source);
    const before = this.writing.get(source) ?? Promise.resolve();
    // A phone that can't write keeps the values while the app runs.
    this.writing.set(
      source,
      before
        .then(() => this.write(source))
        .then(
          () => void this.failed.delete(source),
          () => void this.failed.add(source),
        ),
    );
  }
}
