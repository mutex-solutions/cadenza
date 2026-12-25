// The phone app's saving on a phone of its own: its files, one page, and what sends the notes that wait. It can be
// killed at any moment and started again from its files.
import { isGone, mergeNote, NoteHold, NoteWaits, type NoteHoldState } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { sendWaiting } from "../../../apps/mobile/src/lib/notes/outbox.ts";
import { NoteSession } from "../../../apps/mobile/src/lib/notes/session.ts";
import { NoteStore, type NoteDisk } from "../../../apps/mobile/src/lib/notes/store.ts";
import { Page, Running, wordsStored, type Device, type News, type World } from "./world.ts";

const away = (e: unknown) => !(e instanceof ApiError) || e.status === 0 || e.status === 429 || e.status >= 502;

export class Phone implements Device {
  readonly name = "phone";
  page: Page | undefined;
  isOpen = false;
  private readonly disc = new Map<string, string>();
  private run: Running;
  private store: NoteStore;
  private session: NoteSession | undefined;
  /** Pages whose file is still theirs: the one on screen, and one that is being left. */
  private readonly using = new Map<string, number>();
  private keys = 0;

  constructor(private readonly world: World) {
    this.run = new Running(world);
    this.store = new NoteStore(this.disk(this.run));
  }

  /** The files as one running app has them: a write takes its time, and one cut short changed nothing. */
  private disk(run: Running): NoteDisk {
    const { disc, world } = this;
    const alive = async () => {
      if (run.dead) await new Promise(() => undefined);
      world.busy++;
    };
    return {
      read: async (name) => (await alive(), disc.get(name)),
      write: async (name, text) => {
        if (world.chance(world.slowFiles)) await world.gate();
        await alive();
        disc.set(name, text);
        wordsStored(text).forEach((w) => world.stored.add(w));
      },
      remove: async (name) => (await alive(), void disc.delete(name)),
      list: async () => (await alive(), [...disc.keys()].map((name) => ({ name }))),
      clear: async () => disc.clear(),
    };
  }

  private get client() {
    return this.run.client;
  }

  async open(): Promise<void> {
    if (this.isOpen) return;
    this.isOpen = true;
    const { run, store, world, client } = this;
    const at = world.at();
    const all = await store.list();
    // A note the server doesn't have yet is opened by its file.
    const record = (await store.find(at)) ?? (at.artifactId || at.draftId ? undefined : all[0]);
    if (run !== this.run || !this.isOpen) return;
    const key = record?.key ?? `n${++this.keys}`;
    const resumed = !!record?.state;
    const link = resumed ? NoteHold.from(client, record.state as NoteHoldState) : new NoteHold(client, at);
    const page = new Page(world, "p");
    const session: NoteSession = new NoteSession({
      store,
      key,
      link,
      record,
      resumed,
      apply: (next, from) => page.apply(next, from),
      merge: mergeNote,
      waits: (e) => (e instanceof NoteWaits ? e : undefined),
      deleted: isGone,
      away,
      errorText: String,
      now: Date.now,
      setTimer: (f, ms) => setTimeout(() => run.dead || f(), ms),
      clearTimer: (t) => clearTimeout(t as ReturnType<typeof setTimeout>),
      onChange: (s) => {
        // The page opens with the first text there is; later ones are brought in.
        if (!s.loaded || this.page || this.session !== session) return;
        page.text = s.text;
        this.page = page;
      },
    });
    this.session = session;
    this.using.set(key, (this.using.get(key) ?? 0) + 1);
    this.end = () => {
      page.end();
      void session
        .leave()
        .catch(() => undefined)
        .finally(() => this.using.set(key, (this.using.get(key) ?? 1) - 1));
    };
    void session.start();
  }

  private end: () => void = () => undefined;

  typed(): void {
    if (this.page) this.session?.typed(this.page.text);
  }

  hear(e: News): void {
    const { session } = this;
    if (!e) {
      session?.retry();
      session?.changed();
    } else if (session?.isAbout(e)) session.changed();
  }

  away(): void {
    void this.session?.keep();
  }

  back(): void {
    this.session?.retry();
  }

  leave(): void {
    this.end();
    this.closed();
  }

  kill(): void {
    this.run.dead = true;
    this.using.clear();
    this.closed();
    this.run = new Running(this.world);
    this.store = new NoteStore(this.disk(this.run));
  }

  private closed(): void {
    this.end = () => undefined;
    this.page = this.session = undefined;
    this.isOpen = false;
  }

  sendLeft(): Promise<unknown> {
    const { client } = this;
    return sendWaiting(this.store, {
      open: (key) => (this.using.get(key) ?? 0) > 0,
      link: (r) => NoteHold.from(client, r.state as NoteHoldState),
      away,
    }).catch(() => undefined);
  }

  files(): string[] {
    return [...this.disc.values()];
  }

  onDevice(): string[] {
    return [...this.disc.values()].map((f) => {
      const { text } = JSON.parse(f) as { text: { title: string; body: string } };
      return `${text.title}\n${text.body}`;
    });
  }
}
