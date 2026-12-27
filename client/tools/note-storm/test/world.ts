// What the storm's two apps share: chance that can be repeated, a network that holds back, loses, refuses and repeats,
// the news of the server, and the list of every word somebody wrote.
import type { DraftText } from "@cadenza/app-state";
import { createClient, type Client } from "@cadenza/app-transport";
import { noteServer } from "@cadenza/app-state/test/notes";

/** An event of the server as an open page hears it; undefined: the app was away and caught up. */
export type News = { kind: string; thread?: string; ref?: string } | undefined;

/** The whole words of a text. "w1" is not in "w12". */
export const wordsOf = (...texts: string[]): Set<string> => new Set(texts.flatMap((t) => t.split(/\s+/)).filter(Boolean));

/** The words in a stored file, with what it says of texts that aren't shown or answered yet. */
export const wordsStored = (json: string): Set<string> => wordsOf(json.replaceAll("\\n", " ").replaceAll('"', " "));

/** What may happen to a request, and how often. */
const FATES = { well: 44, unsent: 4, starting: 3, busy: 2, heldBack: 15, twice: 4, noAnswer: 8, lateAnswer: 20 };

const never = new Promise<never>(() => undefined);
const tick = setImmediate;

export class World {
  readonly server = noteServer();
  /** The account of somebody else who signs in on one of the devices, and writes nothing. */
  readonly next = noteServer();
  /** Words that have to be somewhere at the end. */
  readonly written = new Set<string>();
  /** Words that were on a device's own storage at some time: from then on a kill is no excuse. */
  readonly stored = new Set<string>();
  readonly log: string[] = [];
  /** Nothing goes wrong any more. */
  calm = false;
  /** The canvas was deleted at some time: who wrote on has a new one. */
  deleted = false;
  /** Nobody writes a title here: the server names the note by its text, and no page may show that name as a title. */
  untitled = false;
  /** A title somebody wrote reached the server: from then on the note has one. */
  titled = false;
  /** Goes up whenever something happens, to know when all is still. */
  busy = 0;
  private count = 0;
  private seen = new Map<string, string>();
  private readonly gates: (() => void)[] = [];
  private readonly ears = new Set<(e: News) => void>();

  /** What happens to the next request. */
  readonly fate: () => keyof typeof FATES;
  /** How often, in a hundred, the phone's storage is slow. */
  readonly slowFiles: number;

  constructor(private state: number) {
    this.state = (state * 48271 + 11) % 2147483647;
    this.fate = this.mixture(FATES);
    this.slowFiles = [0, 10, 10, 40][this.random(4)]!;
  }

  /**
   * Picks one of these by how often each comes, in a mixture of this seed's own: a fault that needs three rare things in
   * a row is found where all three are common.
   */
  mixture<K extends string>(often: Record<K, number>): () => K {
    const all = (Object.keys(often) as K[]).map((what) => ({ what, often: often[what] * [1, 1, 3, 10][this.random(4)]! }));
    const sum = all.reduce((n, a) => n + a.often, 0);
    return () => {
      let at = this.random(sum);
      return all.find((a) => (at -= a.often) < 0)!.what;
    };
  }

  random(below: number): number {
    this.state = (this.state * 48271) % 2147483647;
    return this.state % below;
  }

  chance(percent: number): boolean {
    return !this.calm && this.random(100) < percent;
  }

  word(who: string): string {
    const w = `${who}${++this.count}`;
    this.written.add(w);
    return w;
  }

  /** Waits until somebody opens the gate; at once when all is calm. */
  gate(): Promise<void> {
    return this.calm ? Promise.resolve() : new Promise((open) => this.gates.push(open));
  }

  /** Lets one thing that was held back go on, not always the oldest. */
  letOne(): void {
    this.gates.splice(this.random(this.gates.length || 1), 1)[0]?.();
  }

  letAll(): void {
    this.gates.splice(0).forEach((open) => open());
  }

  hear(f: (e: News) => void): () => void {
    this.ears.add(f);
    return () => void this.ears.delete(f);
  }

  /** Tells every app what changed on the server since the last time. */
  tell(): void {
    const { drafts, notes } = this.server;
    const now = new Map<string, string>();
    this.titled ||= [...drafts.values()].some((d) => d.title);
    for (const [ref, d] of drafts) now.set(`d ${ref}`, `${d.revision} ${d.kept} ${d.artifact_id ?? ""}`);
    for (const [id, n] of notes) now.set(`n ${id}`, String(n.versions.length));
    for (const [key, value] of now) {
      if (this.seen.get(key) === value) continue;
      const [what, id = ""] = key.split(" ");
      const e: News =
        what === "d" ? { kind: "draft.changed", ref: id, thread: drafts.get(id)?.artifact_id } : { kind: "post.added", thread: id };
      this.ears.forEach((f) => f(e));
    }
    this.seen = now;
  }

  /** Everything that can go on without time passing has gone on. */
  async still(): Promise<void> {
    for (let quiet = 0; quiet < 3;) {
      const before = this.busy;
      await new Promise((r) => tick(r));
      quiet = this.busy === before ? quiet + 1 : 0;
    }
  }

  /** The note as the library lists it: once there is one, and it wasn't deleted. */
  at(): { artifactId?: string; draftId?: string } {
    const { drafts, notes } = this.server;
    const artifactId = [...notes].find(([, n]) => !n.deleted)?.[0];
    if (artifactId) return { artifactId };
    const draftId = [...drafts].find(([, d]) => !d.artifact_id)?.[0];
    return draftId ? { draftId } : {};
  }

  /** The canvas goes to the bin somewhere else, or comes back from there. */
  deleteOrRestore(): void {
    const [id, note] = [...this.server.notes].at(-1) ?? [];
    if (!note) return;
    note.deleted = !note.deleted;
    this.deleted = true;
    this.ears.forEach((f) => f({ kind: note.deleted ? "artifact.deleted" : "artifact.restored", thread: id }));
  }

  /** All the server has: the texts now and every version. */
  kept(): string[] {
    const { drafts, notes } = this.server;
    return [...drafts.values(), ...[...notes.values()].flatMap((n) => n.versions)].map((t) => `${t.title}\n${t.body}`);
  }
}

/** One running app: its connection, and its end. What a killed app sent may still arrive; no answer reaches it. */
export class Running {
  dead = false;

  /** server: whoever's account the device sends to now. */
  constructor(
    private readonly world: World,
    private readonly server = () => world.server,
  ) {}

  /** Its connection to the server. A killed app hears nothing more, not even that a request took too long. */
  readonly client: Client = (() => {
    const real = createClient({ fetch: (input, init) => this.ask(input, init) });
    const call = async (...args: Parameters<Client["call"]>) => {
      const end = await real.call(...args).then(
        (answer) => () => answer,
        (e: unknown) => () => {
          throw e;
        },
      );
      return this.dead ? never : end();
    };
    return new Proxy(real, { get: (o, k) => (k === "call" ? call : (Reflect.get(o, k) as unknown)) });
  })();

  private async ask(input: RequestInfo | URL, init: RequestInit | undefined): Promise<Response> {
    const { world } = this;
    const server = this.server();
    world.busy++;
    const fate = world.calm ? "well" : world.fate();
    if (fate === "unsent") throw new TypeError("network");
    if (fate === "starting") return new Response(JSON.stringify({ error: { kind: "internal", message: "starting" } }), { status: 503 });
    if (fate === "busy") return new Response(JSON.stringify({ error: { kind: "rate_limited", message: "slowly" } }), { status: 429 });
    if (fate === "heldBack") await world.gate();
    const go = async () => {
      const answer = await server.fetch(input, init);
      world.busy++;
      world.tell();
      return answer;
    };
    let answer = await go();
    if (fate === "twice") {
      const second = await go();
      if (world.chance(50)) answer = second;
    }
    if (fate === "noAnswer") throw new TypeError("network");
    if (fate === "lateAnswer") await world.gate();
    world.busy++;
    return answer;
  }
}

/** The text on a screen, and somebody's hands on it. */
export class Page {
  text: DraftText = { title: "", body: "", files: [] };
  private last: { before: DraftText; after: DraftText; word: string } | undefined;
  private held: (() => void)[] = [];
  private gone = false;

  constructor(
    private readonly world: World,
    private readonly who: string,
  ) {}

  private is(t: { title: string; body: string }): boolean {
    return t.title === this.text.title && t.body === this.text.body;
  }

  /** Writes one new word: in a line, as a line, or in the title. */
  type(): void {
    const { world } = this;
    const word = world.word(this.who);
    const lines = this.text.body.split("\n");
    const at = world.random(lines.length);
    let { title } = this.text;
    const how = world.random(100);
    // A page's first line is its title: nobody starts under it, unless this note never gets one.
    const { untitled } = world;
    if (!title && !untitled) title = word;
    else if (how < 60) lines[at] = `${lines[at] ?? ""} ${word}`.trim();
    else if (untitled || how < 92) lines.splice(at + world.random(2), 0, word);
    else title = `${title} ${word}`.trim();
    const after = { ...this.text, title, body: lines.join("\n") };
    this.last = { before: this.text, after, word };
    this.text = after;
  }

  /** Makes the first line say the same as the title. */
  repeatTitle(): boolean {
    const { title, body } = this.text;
    if (!title || body.split("\n").includes(title)) return false;
    this.text = { ...this.text, body: `${title}\n${body}` };
    this.last = undefined;
    return true;
  }

  /** Takes back the word written last. False when something else came in since. */
  undo(): boolean {
    const { last } = this;
    if (!last?.before.title || !this.is(last.after)) return false;
    this.text = last.before;
    this.last = undefined;
    this.world.written.delete(last.word);
    return true;
  }

  /** Another text comes in. It may have to wait for a word being composed, or find a page that is just loading again. */
  apply(next: { title: string; body: string }, from: { title: string; body: string }): Promise<boolean> {
    this.world.busy++;
    if (this.gone || !this.is(from) || this.world.chance(8)) return Promise.resolve(false);
    const put = () => {
      this.world.busy++;
      if (this.gone || !this.is(from)) return false;
      this.text = { title: next.title, body: next.body, files: [] };
      return true;
    };
    if (!this.world.chance(25)) return Promise.resolve(put());
    return new Promise((done) => this.held.push(() => done(put())));
  }

  /** The word is composed: what waited comes in. */
  release(): void {
    this.held.splice(0).forEach((f) => f());
  }

  end(): void {
    this.gone = true;
    this.release();
  }
}

/** One of the two apps, with one page for the note. */
export interface Device {
  readonly name: string;
  /** The page, while the note is open and its text is there. */
  readonly page: Page | undefined;
  readonly isOpen: boolean;
  open(): Promise<void>;
  /** The page tells of a change that was typed. */
  typed(): void;
  hear(e: News): void;
  /** The app goes to the background. */
  away(): void;
  /** It is back, or the connection is. */
  back(): void;
  /** The person goes to another page. */
  leave(): void;
  /** The system ends the app: nothing of it goes on. */
  kill(): void;
  /** Sends what closed pages left on the device. */
  sendLeft(): Promise<unknown>;
  /** The texts on the device's own storage. */
  onDevice(): string[];
  /** The files there, as they are. */
  files(): string[];
  /** Somebody else is signed in, with pages of the first person still open. */
  readonly others: boolean;
  /** Somebody else signs in, or the first person again. */
  signIn(others: boolean): void;
}
