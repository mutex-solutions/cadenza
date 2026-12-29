// One run of the storm: a web browser with one tab or two, a phone and an agent write one note in any order over a bad
// connection, and the apps are left, killed and opened again, and somebody else signs in on a device. Then all is calm: no word may be missing, and a line is
// there twice only seldom.
import { vi } from "vitest";
import { Browser, profile } from "./browser.ts";
import { CODEX } from "@cadenza/app-state/test/notes";
import type { Author, MadeBy } from "@cadenza/app-transport/api";
import { Phone } from "./phone.ts";
import { wordsOf, wordsStored, World, type Device, type News } from "./world.ts";

const STEPS = 45;

/** What may happen next, and how often. */
const STEP = {
  type: 32,
  undo: 3,
  repeat: 2,
  wait: 17,
  answer: 10,
  hear: 10,
  composed: 5,
  away: 3,
  back: 2,
  leave: 3,
  kill: 3,
  sendLeft: 3,
  agentReads: 3,
  agentPosts: 3,
  deaf: 2,
  delete: 1,
  account: 1,
};

/** Somebody beside the owner who adds versions: an agent, or an invited person. */
class Writer {
  private read: { version: number; body: string } | undefined;

  constructor(
    private readonly world: World,
    private readonly letter: "a" | "g",
    private readonly by: [MadeBy, Author?],
  ) {}

  private get note() {
    return [...this.world.server.notes][0];
  }

  /** What they read is a version: the server keeps the text first. */
  open(): void {
    this.world.server.idle();
    const versions = this.note?.[1].versions;
    this.read = versions && { version: versions.length, body: versions.at(-1)?.body ?? "" };
  }

  /** Adds a version made from what it read, unless the note moved on. */
  post(): void {
    const { note, read, world } = this;
    if (!note || !read || note[1].versions.length !== read.version) return;
    const lines = read.body.split("\n");
    const post = () => world.server.agentPost(note[0], lines.join("\n"), ...this.by);
    if (!world.server.state.untold && lines.length > 1 && lines[0] === note[1].versions.at(-1)?.title && world.random(2)) {
      // The first line only repeats the note's name, so it goes.
      lines.shift();
      this.read = undefined;
      return void post();
    }
    const word = world.word(this.letter);
    const at = world.random(lines.length);
    if (world.random(2)) lines[at] = `${lines[at] ?? ""} ${word}`.trim();
    else lines.splice(at, 0, word);
    this.read = undefined;
    if (!post()) world.written.delete(word);
  }
}

const GUEST: [MadeBy, Author] = [{ kind: "person" }, { id: "o_eve", handle: "eve", name: "Eve", server: "" }];

const whole = ({ title, body }: { title: string; body: string }) => `${title}\n${body}`.trim();
/**
 * With a server that doesn't say who wrote the title, one that says the same as the first line may be the server's name
 * for a text without one: some pages leave it out.
 */
const guessed = (t: { title: string; body: string }) => (t.title === t.body.split("\n")[0] ? t.body.trim() : whole(t));

/** The news of the server for one app, which hears it late or not at all. */
class Ear {
  private queue: News[] = [];
  private deaf = false;

  constructor(
    world: World,
    readonly d: Device,
  ) {
    world.hear((e) => this.queue.push(e));
  }

  deliver(): void {
    const events = this.queue.splice(0);
    // Away from the server it hears nothing, and later only that something may have changed.
    if (!this.deaf && this.d.isOpen) events.forEach((e) => this.d.hear(e));
  }

  /** Loses the connection for news, or has it back. */
  turn(): void {
    this.deaf = !this.deaf;
    if (this.deaf) return;
    this.queue.length = 0;
    if (this.d.isOpen) this.d.hear(undefined);
  }

  back(): void {
    if (this.deaf) this.turn();
  }
}

/** Lines that are twice in a text below its title. Every line somebody wrote has a word of its own. */
const doubled = (text: string) =>
  text
    .split("\n")
    .slice(1)
    .filter((line, at, all) => line.trim() && all.indexOf(line) !== at);

/** One seed's world with everybody in it. */
class Storm {
  readonly world: World;
  readonly devices: Device[];
  readonly ears: Ear[];
  private readonly writers: Writer[];

  constructor(private readonly seed: number) {
    this.world = new World(seed);
    // One seed in five is a browser without locks; there two tabs can also write between each other's steps.
    const withLocks = seed % 5 !== 0;
    const web = profile(this.world, withLocks);
    const tabs = [new Browser(this.world, web)];
    this.devices = [tabs[0]!, new Phone(this.world)];
    if (this.world.random(2)) this.devices.push((tabs[1] = new Browser(this.world, web, "tab")));
    if (!withLocks) this.writeBetween(web, tabs);
    this.writers = [new Writer(this.world, "a", [CODEX]), new Writer(this.world, "g", GUEST)];
    // One seed in seven has an older server, where the app has to guess who wrote a title and can be wrong: there no
    // title is also the first line, and every note has one.
    const untold = seed % 7 === 0;
    this.world.server.state.untold = untold;
    this.world.untitled = !untold && seed % 3 !== 0 && this.world.random(4) === 0;
    this.ears = this.devices.map((d) => new Ear(this.world, d));
  }

  private writeBetween(web: ReturnType<typeof profile>, tabs: Browser[]): void {
    let inside = false;
    web.between = () => {
      if (inside || !this.world.chance(40)) return;
      inside = true;
      tabs[this.world.random(tabs.length)]!.store();
      inside = false;
    };
  }

  /** On a canvas with a version, or a new one that the web or the phone starts. */
  async start(): Promise<void> {
    const { world, devices, seed } = this;
    const started = seed % 3;
    if (started === 0) world.server.note("t_1", "one\ntwo\nthree");
    for (const d of started === 0 ? devices : [devices[started - 1]!]) void d.open();
    await world.still();
  }

  async step(what: keyof typeof STEP, ear: Ear): Promise<void> {
    const { world, writers } = this;
    const { d } = ear;
    if (what === "type") this.type(d);
    else if (what === "undo") {
      if (d.page?.undo()) d.typed();
    } else if (what === "wait") await vi.advanceTimersByTimeAsync(world.random(1000));
    else if (what === "answer") world.letOne();
    else if (what === "hear") ear.deliver();
    else if (what === "composed") d.page?.release();
    else if (what === "away") d.away();
    else if (what === "back") d.back();
    else if (what === "leave") d.leave();
    else if (what === "kill") this.kill(d);
    else if (what === "sendLeft") void d.sendLeft();
    else if (what === "agentReads") writers[world.random(2)]!.open();
    else if (what === "agentPosts") writers[world.random(2)]!.post();
    else if (what === "repeat") {
      if (!world.server.state.untold && d.page?.repeatTitle()) d.typed();
    } else if (what === "delete") world.deleteOrRestore();
    else if (what === "account") this.changeAccount(d);
    else ear.turn();
    world.tell();
    await world.still();
    this.excuse();
  }

  /** Somebody else signs in on a device; or the first person again, with every page of before closed. */
  private changeAccount(d: Device): void {
    if (!d.others) return d.signIn(true);
    // They may have come in since the last step.
    this.excuse();
    for (const each of this.sharing(d)) each.kill();
    d.signIn(false);
  }

  /** The devices with the same storage: the tabs of one browser, or the phone. */
  private sharing(d: Device): Device[] {
    return this.devices.filter((x) => (x.name === "phone") === (d.name === "phone"));
  }

  /** What the first person wrote and did not send goes from a device as somebody else signs in there. */
  private excuse(): void {
    const { written } = this.world;
    const gone = this.devices.filter((d) => d.others).map((d) => d.name[0]!);
    if (!gone.length) return;
    const safe = wordsOf(...this.world.kept());
    for (const w of written) if (gone.includes(w[0]!) && !safe.has(w)) written.delete(w);
  }

  /** What the next person got of it. */
  leaked(): string[] {
    const got = this.world.next.saves().map((s) => s.body);
    return got.length ? [`the next person got ${JSON.stringify(got)}`] : [];
  }

  private type(d: Device): void {
    const { artifactId, draftId } = this.world.at();
    if (!d.isOpen && (artifactId ?? draftId ?? d.onDevice().length)) void d.open();
    else if (d.page) {
      d.page.type();
      d.typed();
    }
  }

  private kill(d: Device): void {
    const { written, stored } = this.world;
    // Typed a moment ago and on no storage yet: a killed app can't have kept it.
    for (const w of written) if (w.startsWith(d.name[0]!) && !stored.has(w)) written.delete(w);
    d.kill();
  }

  /** Once on a device's storage, a word is there or on the server from then on, at every moment. */
  missing(): string[] {
    const { world, devices } = this;
    const safe = wordsOf(...world.kept());
    const gone = [...world.stored].filter((w) => world.written.has(w) && !safe.has(w));
    if (!gone.length) return [];
    const files = new Set(devices.flatMap((d) => d.files().flatMap((f) => [...wordsStored(f)])));
    return gone.filter((w) => !files.has(w));
  }

  /** Nothing goes wrong any more: all is sent, and both apps are open. */
  async calm(): Promise<void> {
    const { world, ears } = this;
    world.calm = true;
    world.letAll();
    await world.still();
    for (const { d } of ears) if (d.others) this.changeAccount(d);
    await world.still();
    ears.forEach((e) => e.back());
    for (let round = 0; round < 8; round++) {
      world.letAll();
      for (const ear of ears) {
        ear.d.page?.release();
        ear.deliver();
        ear.d.back();
        if (round > 0) void ear.d.sendLeft();
        if (round > 1) void ear.d.open();
        await world.still();
      }
      await vi.advanceTimersByTimeAsync(61_000);
      await world.still();
    }
  }

  /** The lines a text has twice. */
  twice(): string[] {
    return [...new Set(this.world.kept().flatMap(doubled))];
  }

  /** What is wrong once all is calm. */
  wrong(): string[] {
    const { world, devices } = this;
    const { drafts, notes } = world.server;
    const bad: string[] = [];
    const there = wordsOf(...world.kept());
    const lost = [...world.written].filter((w) => !there.has(w));
    if (lost.length) bad.push(`lost ${lost.join(" ")}`);
    // After a deletion each goes on in a canvas of its own.
    if (world.deleted) return bad;
    const { untold } = world.server.state;
    const asShown = untold ? guessed : whole;
    const title = [...drafts.values()].at(-1)?.title;
    if (!untold && world.titled && !title) bad.push("the title is gone");
    if (!untold && world.untitled && title) bad.push(`the title ${JSON.stringify(title)}, which nobody wrote`);
    const shown = devices.map((d) => d.page && asShown(d.page.text));
    const [now] = [...drafts.values()].slice(-1).map(asShown);
    if (now !== undefined && shown.some((s) => s !== now))
      bad.push(`shows ${JSON.stringify(shown)}, the server has ${JSON.stringify(now)}`);
    if (notes.size + [...drafts.values()].filter((x) => !x.artifact_id).length > 1) bad.push("two notes");
    return bad;
  }
}

/**
 * Runs one seed. bad: what is wrong; nothing, when every word is there and all show one text. twice: lines that are there
 * twice. A save whose answer was lost goes out again, and where somebody else changed the line next to its own by then and
 * no version shows that it arrived, nothing says that the lines are the same ones.
 */
export async function storm(seed: number): Promise<{ bad: string[]; twice: string[] }> {
  vi.setSystemTime(1_000_000);
  const s = new Storm(seed);
  const { world, devices, ears } = s;
  const end = (bad: string[]) => {
    devices.forEach((d) => d.kill());
    return { bad: bad.map((b) => `seed ${seed}: ${b}`), twice: s.twice().map((line) => `seed ${seed}: ${line}`) };
  };
  await s.start();
  // Without a deletion there is one canvas at the end, and all show it.
  const pick = world.mixture({ ...STEP, delete: seed % 2 });
  for (let step = 0; step < STEPS; step++) {
    const ear = ears[world.random(ears.length)]!;
    const what = pick();
    world.log.push(`${ear.d.name} ${what}`);
    await s.step(what, ear);
    const leaked = s.leaked();
    if (leaked.length) return end([`${leaked.join()} at step ${step} (${ear.d.name} ${what})`]);
    const lost = s.missing();
    if (lost.length) return end([`lost ${lost.join(" ")} at step ${step} (${ear.d.name} ${what})`]);
    if (world.random(2)) ears.forEach((e) => e.deliver());
  }
  await s.calm();
  return end([...s.leaked(), ...s.wrong()]);
}
