// The web app's saving in a browser of its own: its storage and locks, which its tabs share, and a tab, which can be
// killed and opened again.
import { AsyncLocalStorage } from "node:async_hooks";
import { vi } from "vitest";
import { forgetWords } from "../../../apps/web/src/app/unsentWords.ts";
import { sendUnsentNotes } from "../../../apps/web/src/features/artifact/note/noteSending.ts";
import { NoteSession } from "../../../apps/web/src/features/artifact/note/noteSession.ts";
import { startNote } from "../../../apps/web/src/features/artifact/note/noteStart.ts";
import { Page, Running, wordsStored, type Device, type News, type World } from "./world.ts";

/** localStorage as the app uses it: its keys are the object's own. */
function storage(world: World, shared: { between: () => void; atWrite?: () => void }): Record<string, string> {
  const items: Record<string, string> = {};
  const methods: Record<string, unknown> = {
    getItem: (k: string) => items[k] ?? null,
    setItem: (k: string, v: string) => {
      world.busy++;
      if (k.includes("/note/")) {
        // Another tab forgets everything after this one looked who is signed in and before it writes.
        const { atWrite } = shared;
        shared.atWrite = undefined;
        atWrite?.();
      }
      items[k] = v;
      wordsStored(v).forEach((w) => world.stored.add(w));
    },
    removeItem: (k: string) => {
      // Tabs run side by side: another one may write after this one looked and before it removes.
      shared.between();
      delete items[k];
    },
  };
  vi.stubGlobal("localStorage", new Proxy(items, { get: (_, k: string) => methods[k] ?? items[k] }));
  return items;
}

/** The tab whose code is running: a lock is its own. */
const running = new AsyncLocalStorage<Running>();

/** navigator.locks for one browser: who holds what. A killed tab's locks are free again. */
function locks(): Map<string, Running | undefined> {
  const held = new Map<string, Running | undefined>();
  const request = async (name: string, _: unknown, f: (lock: object | null) => unknown) => {
    const tab = running.getStore();
    if (held.has(name)) return f(null);
    held.set(name, tab);
    try {
      return await f({ name });
    } finally {
      if (held.get(name) === tab) held.delete(name);
    }
  };
  vi.stubGlobal("navigator", { locks: { request } });
  return held;
}

/** What the tabs of one browser share. A page over plain HTTP has no locks. */
export function profile(world: World, withLocks: boolean) {
  const shared = { between: () => undefined as void, atWrite: undefined as (() => void) | undefined, others: false };
  const items = storage(world, shared);
  const held = locks();
  if (!withLocks) vi.stubGlobal("navigator", {});
  return Object.assign(shared, { items, locks: held });
}

let editors = 0;

export class Browser implements Device {
  page: Page | undefined;
  isOpen = false;
  private run: Running;
  private session: NoteSession | undefined;
  /** Counts the times the page was opened: one that was left while it loaded shows nothing any more. */
  private turn = 0;
  /** News that came while the page was loading. */
  private missed = false;

  constructor(
    private readonly world: World,
    private readonly shared: ReturnType<typeof profile>,
    readonly name = "web",
  ) {
    this.run = this.starts();
  }

  private starts(): Running {
    return new Running(this.world, () => (this.others ? this.world.next : this.world.server));
  }

  get others(): boolean {
    return this.shared.others;
  }

  /** The tab where they sign in forgets the words here. Pages that are open stay so until they are closed. */
  signIn(others: boolean): void {
    const now = () => {
      forgetWords();
      this.shared.others = others;
    };
    if (!others) return now();
    // At the next moment this tab writes; if it has nothing to write, at once.
    this.shared.atWrite = now;
    this.store();
    const waits = this.shared.atWrite;
    this.shared.atWrite = undefined;
    waits?.();
  }

  private get items() {
    return this.shared.items;
  }

  private get client() {
    return this.run.client;
  }

  open(): Promise<void> {
    return running.run(this.run, () => this.load());
  }

  private async load(): Promise<void> {
    if (this.isOpen || this.others) return;
    this.isOpen = true;
    this.missed = false;
    const { run, world } = this;
    const turn = ++this.turn;
    const here = () => run === this.run && this.isOpen && turn === this.turn;
    try {
      // A new note that a closed tab left is sent as the app starts; the library then has it.
      if (!world.at().draftId && !world.at().artifactId && this.onDevice().length) {
        await this.sendLeft();
        if (!here()) return;
        if (!world.at().draftId && !world.at().artifactId) return void (this.isOpen = false);
      }
      const start = await startNote(this.client, "home", world.at(), () => `e${++editors}`);
      if (!here()) return start.release();
      const page = new Page(world, this.name[0]!);
      page.text = { ...start.text, files: [] };
      let last: { title: string; body: string } | undefined;
      const session = new NoteSession(
        {
          scope: "home",
          show: () => undefined,
          paper: {
            text: () => last ?? page.text,
            // As the page does it: once it is gone, the text it had still takes in what comes.
            apply: (next, from) => {
              if (!last) return page.apply(next, from);
              if (last.title !== from.title || last.body !== from.body) return Promise.resolve(false);
              last = { title: next.title, body: next.body };
              return Promise.resolve(true);
            },
            setReadOnly: () => undefined,
          },
        },
        start,
      );
      this.page = page;
      this.session = session;
      this.end = () => (last = page.text);
      if (this.missed) session.heard();
    } catch {
      if (here()) this.isOpen = false;
    }
  }

  private end: () => void = () => undefined;

  typed(): void {
    this.session?.changed();
  }

  hear(e: News): void {
    const { session } = this;
    this.missed = true;
    if (session && (!e || session.hold.isAbout(e))) session.heard();
  }

  away(): void {
    void this.session?.leave();
  }

  back(): void {
    void this.session?.flush().catch(() => undefined);
  }

  leave(): void {
    this.end();
    void this.session?.leave();
    this.session?.close();
    this.page?.end();
    this.closed();
  }

  kill(): void {
    this.run.dead = true;
    const items = { ...this.items };
    const { between } = this.shared;
    this.shared.between = () => undefined;
    this.session?.close();
    this.shared.between = between;
    // What the tab would still have stored as it closed is not there: it was killed.
    for (const k of Object.keys(this.items)) delete this.items[k];
    Object.assign(this.items, items);
    for (const [name, tab] of this.shared.locks) if (tab === this.run) this.shared.locks.delete(name);
    this.closed();
    this.run = this.starts();
  }

  private closed(): void {
    // A second leave must not copy the dead page over changes received after it closed.
    this.end = () => undefined;
    this.page = this.session = undefined;
    this.isOpen = false;
  }

  /** Its storing pause ends just now. */
  store(): void {
    this.session?.store();
  }

  sendLeft(): Promise<unknown> {
    return running.run(this.run, () => sendUnsentNotes(this.client, "home").catch(() => undefined));
  }

  files(): string[] {
    return Object.values(this.items);
  }

  onDevice(): string[] {
    return Object.entries(this.items).flatMap(([k, v]): string[] => {
      if (!k.includes("/note/")) return [];
      const { text } = (JSON.parse(v) as { kept: { text: { title: string; body: string } } }).kept;
      return [`${text.title}\n${text.body}`];
    });
  }
}
