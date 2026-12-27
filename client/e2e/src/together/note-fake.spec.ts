import { noteServer } from "@cadenza/app-state/test/notes";
import { ApiError, createClient, type Client } from "@cadenza/app-transport";
import type { DraftOutput } from "@cadenza/app-transport/api";
import type { Cadenza } from "../fixtures.ts";
import type { Agent } from "./agent.ts";
import { allowEditing, scenario } from "./next.ts";
import { expect } from "./fixtures.ts";

// The unit tests of a canvas that saves itself, and their random runs, use a server in memory. This says that it
// follows the real one's rules: both get the same random calls, and must refuse, count and keep the same.

// NOTE_RUNS="1-40" makes more runs, or one again that failed.
const [first = 1, last = first] = (process.env.NOTE_RUNS ?? "1-12").split("-").map(Number);
const STEPS = 30;

/** One of the two servers, with what differs between any two: its canvas's id, and the number it counts a draft from. */
interface Side {
  client: Client;
  canvas: string;
  canvases: string[];
  /** The revisions of each draft, in the order they came. */
  revisions: Map<string, number[]>;
}

/** An answer, with the canvas and the revision by their place in the order they came. */
interface Said {
  canvas?: string;
  revision?: [draft: string, revision: number];
  [more: string]: unknown;
}

const place = <T>(all: T[], one: T): number => (all.includes(one) ? all.indexOf(one) : all.push(one) - 1);

async function said<T>(side: Side, call: Promise<T>, pick: (out: T) => Said): Promise<Record<string, unknown>> {
  const named = (id: string | undefined) => (id ? `canvas ${place(side.canvases, id)}` : undefined);
  try {
    const { canvas, revision, ...out } = pick(await call);
    if (!revision) return { ...out, canvas: named(canvas) };
    const [draft, count] = revision;
    const seen = side.revisions.get(draft) ?? [];
    side.revisions.set(draft, seen);
    return { ...out, canvas: named(canvas), revision: place(seen, count) };
  } catch (e) {
    if (!(e instanceof ApiError)) throw e;
    return { refused: e.kind, canvas: named(e.artifactId) };
  }
}

const saved = (o: DraftOutput): Said => ({
  title: o.title,
  revision: [o.id, o.revision],
  base: o.base_version ?? 0,
  canvas: o.artifact_id,
});

/** One random run against both servers. */
class Run {
  private readonly fake = noteServer();
  private readonly one: Side;
  private readonly two: Side;
  private readonly log: string[] = [];
  private drafts: string[];
  private base = 0;
  private allowed = false;
  private n: number;

  constructor(
    private readonly seed: number,
    private readonly cadenza: Cadenza,
    private readonly codex: Agent,
  ) {
    this.n = seed * 7919;
    const side = (client: Client): Side => ({ client, canvas: "", canvases: [], revisions: new Map() });
    this.one = side(cadenza.owner.client);
    this.two = side(createClient({ fetch: this.fake.fetch }));
    this.drafts = [this.newId()];
  }

  private random(below: number): number {
    this.n = (this.n * 48271) % 2147483647;
    return this.n % below;
  }

  private newId(): string {
    return `d_${Array.from({ length: 26 }, () => "abcdefghijklmnopqrstuvwxyz234567"[this.random(32)]).join("")}`;
  }

  /** The same call to both, which must say the same. */
  private async both<T>(what: string, call: (side: Side) => Promise<T>, pick: (out: T) => Said): Promise<void> {
    const { one, two, log, seed } = this;
    const [a, b] = [await said(one, call(one), pick), await said(two, call(two), pick)];
    log.push(`${what} ${JSON.stringify(a)}`);
    expect(b, `run ${seed}\n${log.join("\n")}`).toEqual(a);
  }

  /** Everything there is to read. */
  private async look(): Promise<void> {
    if (this.one.canvas)
      await this.both(
        "view",
        ({ client, canvas }) => client.call("thread-view", { params: { id: canvas } }),
        ({ posts, draft: d, titled }) => ({
          titled,
          versions: posts.map((p) => [p.seq, p.title, p.summary]),
          ...(d && { revision: [d.id, d.revision], draft: [d.base_version ?? 0, !!d.live, !!d.dirty] }),
        }),
      );
    for (const id of this.drafts)
      await this.both(
        "draft",
        ({ client }) => client.call("draft", { params: { id } }),
        (d) => {
          this.base = d.base_version ?? 0;
          return { text: [d.title, d.body], revision: [id, d.revision], base: this.base, live: !!d.live, canvas: d.artifact_id };
        },
      );
  }

  /** The draft a side has under this id, if any. */
  private at = (side: Side, id: string) => side.client.call("draft", { params: { id } }).catch(() => undefined);

  async step(step: number): Promise<void> {
    const there: string[] = [];
    for (const d of this.drafts) if (await this.at(this.one, d)) there.push(d);
    // Now and then one that is gone.
    const some = there.length && this.random(8) ? there : this.drafts;
    const id = some[this.random(some.length)]!;
    const what = this.random(12);
    if (what < 6) await this.save(step, id, what === 5, there.includes(id));
    else if (what < 9)
      await this.both(
        "keep",
        (s) => s.client.call("draft-publish", { params: { id }, query: { revision: this.revision(s, id), keep: true } }),
        (o) => ({ canvas: o.artifact_id, version: o.version }),
      );
    else if (what === 9 && this.one.canvas) await this.agentPosts(step);
    else if (what === 10)
      await this.both(
        "discard",
        (s) => s.client.call("draft-discard", { params: { id }, query: { revision: this.revision(s, id) } }),
        () => ({}),
      );
    for (const s of [this.one, this.two]) s.canvas ||= (await this.at(s, id))?.artifact_id ?? "";
    await this.look();
  }

  /** The revision an editor knows; an older one when `late`. */
  private revision({ revisions }: Side, id: string, late = this.n % 4 === 0): number {
    const all = revisions.get(id) ?? [];
    return (late ? all.at(-2) : undefined) ?? all.at(-1) ?? 1;
  }

  private async save(step: number, id: string, first: boolean, there: boolean): Promise<void> {
    const text = {
      title: ["", "Plan", "Plan", `Plan ${step}`][this.random(4)]!,
      body: this.random(5) ? `line ${step}\nline` : "line",
      files: [],
      base_version: this.random(4) ? this.base : Math.max(0, this.base - 1),
      live: true,
    };
    if (!first)
      return this.both("save", (s) => s.client.call("draft-save", { body: { id, ...text, revision: this.revision(s, id) } }), saved);
    // A save repeated while its draft is there. The apps never use an id again once its draft is gone.
    const new_id = this.random(3) || !there ? this.newId() : id;
    this.drafts = [...new Set([...this.drafts, new_id])];
    return this.both(
      "first save",
      ({ client, canvas }) => client.call("draft-save", { body: { new_id, ...(canvas && { artifact_id: canvas }), ...text, revision: 0 } }),
      saved,
    );
  }

  private async agentPosts(step: number): Promise<void> {
    const { one, two, codex, cadenza, fake } = this;
    if (this.allowed) await codex.run("open", one.canvas, "--edit");
    else {
      // A new canvas is for its person only: an agent can't even ask until its title shows.
      await one.client.call("artifact-access-set", { params: { id: one.canvas }, body: { rule: "follow", hidden: false } });
      await allowEditing(cadenza, codex, one.canvas);
    }
    this.allowed = true;
    const last = async () => (await one.client.call("thread-view", { params: { id: one.canvas } })).posts.at(-1);
    await codex.post((await last())?.title ?? "", `agent ${step}\nline`, "--artifact", one.canvas);
    // As the agent's reading did: the first one keeps what the person wrote as a version, and is refused.
    const text = (await last())?.summary ?? "";
    if (!fake.agentPost(two.canvas, text)) fake.agentPost(two.canvas, text);
    this.log.push("agent's version");
  }
}

scenario("editing", "the unit tests' server in memory answers a canvas's saves as the real one", async ({ cadenza, codex }) => {
  for (let seed = first; seed <= last; seed++) {
    const run = new Run(seed, cadenza, codex);
    for (let step = 0; step < STEPS; step++) await run.step(step);
  }
});
