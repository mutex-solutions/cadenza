// Brings attached files up, one by one, while the words they belong to are still being written. The list lives with the
// words (keptFiles.ts); here is only what this run of the app knows: how far each is, why one failed, and its bytes.
import { ApiError, errorLine, heldBack, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { attachWords } from "./attachWords.ts";
import { filesText, isUp, keptFiles, MAX_FILES, refsOf, type AttachedFile, type FileState, type KeptFile } from "./keptFiles.ts";
import { newId } from "./newId.ts";
import { attachProblem } from "./uploads.ts";

/** Where the files of one answer or comment are kept. */
export interface AttachPlace {
  read(): string | null | undefined;
  /** changed: the person added or removed one, so what was sent before was something else. */
  keep(files: string | undefined, changed: boolean): void;
}

/** A file somebody picked; type is the one it is checked by. */
export interface PickedFile<S> {
  name: string;
  size: number;
  type: string;
  source: S;
}

export interface AttachHow<S> {
  /** Makes one file ready and stores it. */
  send(source: S, file: KeptFile, how: { signal: AbortSignal; onPart: (part: number) => void }): Promise<FileRef>;
  /** Keeps the bytes on the device; the file is read from what it returns. */
  hold?(source: S, file: KeptFile): Promise<S>;
  /** The bytes an earlier run of the app held. */
  restore?(file: KeptFile): S | undefined;
  /** The bytes are not needed any more. */
  drop?(file: KeptFile): void;
}

interface Live<S> {
  source: S;
  /** The words it was last seen with: those of a skipped question move when you answer it after all. */
  place: AttachPlace;
  state: Exclude<FileState, "gone">;
  part: number;
  error?: unknown;
  /** The connection came back while it was going up: a failure may be of the one before. */
  again?: boolean;
  stop: AbortController;
  run: Promise<void>;
}

/** The server doesn't take this file, as when it is too large: another try can't help. */
const isRefusal = ({ state, error }: { state: FileState; error?: unknown }): boolean =>
  state === "failed" && error instanceof ApiError && error.kind === "invalid";

/** Files that go up at the same time; the others wait for one of them. */
const AT_ONCE = 2;

export class Attaching<S> {
  private readonly live = new Map<string, Live<S>>();
  private readonly listeners = new Set<() => void>();
  private readonly queue: (() => void)[] = [];
  private running = 0;
  private readonly how: AttachHow<S>;
  /** Goes up with every change, for a screen to follow. */
  version = 0;

  constructor(how: AttachHow<S>) {
    this.how = how;
  }

  readonly subscribe = (f: () => void): (() => void) => {
    this.listeners.add(f);
    return () => void this.listeners.delete(f);
  };

  list(place: AttachPlace): AttachedFile[] {
    return keptFiles(place.read()).map((f) => {
      if (isUp(f)) return { ...f, state: "ready", part: 1 };
      const live = this.known(f, place);
      if (!live) return { ...f, state: "gone", part: 0 };
      // Up, and the words that say so are about to be kept.
      const why = live.error ? errorLine(live.error) : undefined;
      return { ...f, state: live.state, part: live.part, ...(why ? { why } : {}), ...(isRefusal(live) ? { refused: true } : {}) };
    });
  }

  /** Whether closing the page would lose the bytes of a file that isn't up, also of words no form shows now. */
  losable(): boolean {
    return [...this.live].some(([id, l]) => l.state !== "ready" && keptFiles(l.place.read()).some((f) => f.id === id));
  }

  /** The bytes of a file, while they are here. */
  sourceOf(id: string): S | undefined {
    return this.live.get(id)?.source;
  }

  /** Adds files and starts to bring them up; the first takes the place of the lost one with the id instead. Returns why some were not added. */
  add(place: AttachPlace, picked: readonly PickedFile<S>[], instead?: string): string[] {
    const refused: string[] = [];
    const over: string[] = [];
    let lost = instead;
    for (const { source, name, size, type } of picked) {
      const files = keptFiles(place.read());
      // Picked again because its bytes were lost: it takes its old place.
      const again = this.list(place).find((f) => f.state === "gone" && (lost ? f.id === lost : f.name === name));
      const problem = attachProblem({ name, size, type });
      if (problem) refused.push(problem);
      else if (!again && files.length >= MAX_FILES) over.push(name);
      else {
        const file: KeptFile = { id: again?.id ?? newId(), name, size, type };
        place.keep(filesText(again ? files.map((f) => (f.id === file.id ? file : f)) : [...files, file]), true);
        this.start(place, file, source);
        lost = undefined;
      }
    }
    return over.length ? [...refused, attachWords.tooMany(over)] : refused;
  }

  retry(place: AttachPlace, id: string): void {
    const file = keptFiles(place.read()).find((f) => f.id === id);
    const live = file && this.known(file, place);
    if (file && live && live.state !== "up" && !isRefusal(live) && !isUp(file)) this.start(place, file, live.source);
  }

  /**
   * The connection is back: what waited for it goes up by itself, once. The words still wait for Send. A file
   * the server let go of after a day goes up with the send itself (again, settle).
   */
  readonly back = (): void => {
    for (const [id, live] of this.live) {
      const file = keptFiles(live.place.read()).find((f) => f.id === id);
      if (live.state === "up") live.again = true;
      else if (file && live.state === "waits" && !file.ref) this.start(live.place, file, live.source);
    }
  };

  remove(place: AttachPlace, id: string): void {
    const files = keptFiles(place.read());
    this.free(files.filter((f) => f.id === id));
    place.keep(filesText(files.filter((f) => f.id !== id)), true);
    this.changed();
  }

  /** The words went: nothing of their files is needed here any more. */
  free(files: readonly KeptFile[]): void {
    for (const f of files) {
      this.live.get(f.id)?.stop.abort();
      this.live.delete(f.id);
      this.how.drop?.(f);
    }
  }

  /** The words went with these files. What was added while they were on their way stays. */
  sent(place: AttachPlace, files: readonly KeptFile[]): void {
    const left = new Set(keptFiles(place.read()).map((f) => f.id));
    this.free(files.filter((f) => !left.has(f.id)));
  }

  /**
   * Before words that waited are sent: brings up once more the files the server let go of meanwhile. Returns those, by
   * id, as they are now; fails when the bytes of one are not here.
   */
  async again(files: readonly KeptFile[]): Promise<Map<string, KeptFile>> {
    const old = files.filter((f) => !isUp(f)).map((file) => ({ file, source: this.live.get(file.id)?.source ?? this.how.restore?.(file) }));
    const lost = old.filter((f) => f.source === undefined).map((f) => f.file.name);
    if (lost.length) throw new PlainError(attachWords.late(lost));
    const { signal } = new AbortController();
    const up = old.map(async ({ file, source }) => {
      const at = Date.now();
      const ref = await this.inTurn(() => this.how.send(source as S, file, { signal, onPart: () => undefined }));
      return [file.id, { ...file, ref, at }] as const;
    });
    return new Map(await Promise.all(up));
  }

  /** Before words are sent: waits for their files, and tries the ones that failed once more. Returns them; fails when one isn't up. */
  async settle(place: AttachPlace): Promise<FileRef[]> {
    for (const f of this.list(place)) if (f.state === "waits" || f.state === "failed") this.retry(place, f.id);
    await Promise.all(this.list(place).map((f) => (f.state === "ready" ? undefined : this.live.get(f.id)?.run)));
    const left = this.list(place).filter((f) => f.state !== "ready");
    const gone = left.filter((f) => f.state === "gone");
    const names = (of: readonly KeptFile[]) => of.map((f) => f.name);
    if (gone.length) throw new PlainError(gone.every((f) => f.ref) ? attachWords.late(names(gone)) : attachWords.lost(names(gone)));
    for (const f of left) throw heldBack(this.live.get(f.id)?.error) ?? new PlainError(attachWords.lost([f.name]));
    return refsOf({ files: place.read() });
  }

  private known(file: KeptFile, place: AttachPlace): Live<S> | undefined {
    const live = this.live.get(file.id);
    if (live) {
      live.place = place;
      // The server let go of it since.
      if (file.ref && live.state === "ready") live.state = "waits";
      return live;
    }
    const source = this.how.restore?.(file);
    if (source === undefined) return undefined;
    const held: Live<S> = { source, place, state: "waits", part: 0, stop: new AbortController(), run: Promise.resolve() };
    this.live.set(file.id, held);
    return held;
  }

  private start(place: AttachPlace, file: KeptFile, source: S): void {
    const live: Live<S> = { source, place, state: "up", part: 0, stop: new AbortController(), run: Promise.resolve() };
    this.live.set(file.id, live);
    live.run = this.bringUp(file, live);
    this.changed();
  }

  private async bringUp(file: KeptFile, live: Live<S>): Promise<void> {
    const { signal } = live.stop;
    try {
      // A device without room for a copy still has the file it was picked from.
      if (this.how.hold) live.source = await this.how.hold(live.source, file).catch(() => live.source);
      let at = 0;
      const ref = await this.inTurn(() => {
        at = Date.now();
        return signal.aborted ? undefined : this.how.send(live.source, file, { signal, onPart: this.follow(live) });
      });
      if (signal.aborted || !ref) return;
      const { place } = live;
      const files = keptFiles(place.read());
      if (!files.some((f) => f.id === file.id)) {
        // Sent without it, forgotten, or with words nothing has shown yet: those ask for it again.
        live.state = "waits";
        return;
      }
      live.state = "ready";
      live.part = 1;
      place.keep(filesText(files.map((f) => (f.id === file.id ? { ...f, ref, at } : f))), false);
    } catch (e) {
      const away = e instanceof ApiError && e.offline;
      if (away && live.again && !signal.aborted) {
        live.again = false;
        return await this.bringUp(file, live);
      }
      live.state = away ? "waits" : "failed";
      live.error = e;
    } finally {
      if (signal.aborted) this.how.drop?.(file);
      this.changed();
    }
  }

  /** Tells the screen of each whole percent. */
  private follow(live: Live<S>): (part: number) => void {
    return (part) => {
      const now = Math.min(1, Math.max(live.part, part));
      const told = Math.floor(live.part * 100);
      live.part = now;
      if (Math.floor(now * 100) !== told) this.changed();
    };
  }

  private async inTurn<T>(work: () => Promise<T> | undefined): Promise<T | undefined> {
    if (this.running >= AT_ONCE) await new Promise<void>((go) => this.queue.push(go));
    else this.running++;
    try {
      return await work();
    } finally {
      const next = this.queue.shift();
      if (next) next();
      else this.running--;
    }
  }

  private changed(): void {
    this.version++;
    for (const f of this.listeners) f();
  }
}
