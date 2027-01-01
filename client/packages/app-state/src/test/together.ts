// Two people and an agent on one note, in random orders: what each page has to give, and what must be true at the end.
// Every line somebody wrote is in some version, and whoever's line isn't in the newest one was told of it, once.
import { createClient, type Client } from "@cadenza/app-transport";
import type { NoteStrip } from "../artifact/noteWords.ts";
import { noteServer } from "./noteServer.ts";

/** An open note of one person. The app around it is the test's. */
export interface TogetherPage {
  /** The lines as they are in the editor. */
  body(): string;
  type(body: string): void;
  /** Nothing is typed for so long that the text goes out. */
  pause(): Promise<void>;
  /** The server says that the note changed, or the connection is back. */
  heard(): Promise<void>;
  strip(): NoteStrip | undefined;
  /** OK on the strip. */
  ok(): void;
  /** Back: the page closes, and its last save goes on. */
  leave(): Promise<void>;
  /** The tab or the app is closed: what it had not stored or sent is gone. */
  close(): Promise<void>;
}

export interface TogetherPerson {
  /** "" is the owner. */
  handle: string;
  client: Client;
}

export interface TogetherApp {
  open(person: TogetherPerson): Promise<TogetherPage>;
  /** The app sends what closed pages left. */
  send(person: TogetherPerson): Promise<void>;
}

function rng(seed: number) {
  let a = seed >>> 0;
  return (below: number) => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = Math.imul(a ^ (a >>> 15), a | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) % below;
  };
}

const START = "zero\n\none\n\ntwo";
const NAMES: Record<string, string> = { "": "Long", lea: "Lea", mai: "Mai" };

type Server = ReturnType<typeof noteServer>;
type Versions = NonNullable<ReturnType<Server["notes"]["get"]>>["versions"];
/** What somebody read, and who. */
interface Said {
  who: string;
  strip: NoteStrip;
}

function personOn(server: Server, handle: string) {
  const fetch = server.as(handle, NAMES[handle]);
  const p = { handle, away: false, page: undefined as TogetherPage | undefined, showing: "" };
  const client = createClient({
    showsAuthors: "always",
    fetch: (...args) => (p.away ? Promise.reject(new TypeError("network")) : fetch(...args)),
  });
  return Object.assign(p, { person: { handle, client } satisfies TogetherPerson });
}
type One = ReturnType<typeof personOn>;

/** For the log: a text in one line, and what somebody has before them. */
const inOne = (text: string) => text.replaceAll("\n\n", "|");
const shown = (p: One) => `${p.handle || "owner"}${p.away ? " (away)" : ""}: ${p.page ? inOne(p.page.body()) : "closed"}`;

/** `body` with `line` in place of one of its lines, and which one that was. */
function lineIn(body: string, line: string, random: (below: number) => number) {
  const lines = body.split("\n");
  const at = lines.flatMap((l, i) => (l ? [i] : []));
  const i = at[random(at.length)] ?? 0;
  const was = lines[i] ?? "";
  lines[i] = line;
  return { was, next: lines.join("\n") };
}

interface Outcome {
  versions: Versions;
  /** Who wrote each line. */
  by: Map<string, string>;
  /** Lines that somebody who had them before them wrote another in place of. */
  over: Set<string>;
  said: Said[];
  handles: string[];
}

/** Whether each line is in a version, and whether whoever's isn't in the newest one was told of it. */
function judge({ versions, by, over, said, handles }: Outcome) {
  const wrong: string[] = [];
  const newest = versions.at(-1)!.body.split("\n");
  let told = 0;
  let alone = 0;
  for (const [line, who] of by) {
    const at = versions.flatMap((v, i) => (v.body.split("\n").includes(line) ? [i + 1] : []));
    if (newest.includes(line) || over.has(line)) continue;
    // The server kept the owner's text by itself, as for an agent that saves: nobody said then what it was begun on.
    const after = versions[at.at(-1) ?? 0];
    if (!at.length) wrong.push(`${line} is in no version`);
    else if (said.some((s) => (who === "agent" || s.who === who) && at.includes(s.strip.version ?? 0))) told++;
    else if (after?.by.kind === "owner" && !after.written_on) alone++;
    else wrong.push(`nobody told ${who || "owner"} of ${line}, in version ${at.join()}`);
  }
  for (const who of handles) wrong.push(...misread(who, versions, said));
  return { wrong: [...new Set(wrong)], told, alone };
}

/** What one person read twice, or read of themselves as of somebody else. */
function misread(who: string, versions: Versions, said: Said[]): string[] {
  const wrong: string[] = [];
  const mine = said.filter((s) => s.who === who);
  for (const { strip } of mine) {
    if (mine.filter((s) => s.strip.version === strip.version).length > 1)
      wrong.push(`${who || "owner"} is told twice of version ${strip.version}`);
    if (strip.text.startsWith("You ") || strip.text.startsWith(NAMES[who]!))
      wrong.push(`${who || "owner"} reads of themselves: ${strip.text}`);
    const v = versions[(strip.version ?? 0) - 1];
    const mineThere = (v?.author?.handle ?? "") === who && v?.by.kind !== "agent";
    if (mineThere && strip.text.includes("Yours were kept"))
      wrong.push(`${who || "owner"} is told that somebody else wrote version ${strip.version}`);
  }
  return wrong;
}

/** The note, who is on it, and what each of them may do next. */
function room(app: TogetherApp, handles: [string, string], random: (below: number) => number) {
  const server = noteServer();
  server.note("t_1", START);
  const { versions } = server.notes.get("t_1")!;
  const log: string[] = [];
  /** Lines that somebody who had them before them wrote another in place of. */
  const over = new Set<string>();
  const by = new Map<string, string>();
  const said: Said[] = [];
  let words = 0;
  const people = handles.map((handle) => personOn(server, handle));
  /** What each has before them now. */
  const look = () => {
    for (const p of people) {
      const strip = p.page?.strip();
      const now = strip ? `${strip.text} ${strip.version ?? 0}` : "";
      if (strip && now !== p.showing) {
        said.push({ who: p.handle, strip });
        log.push(`   ${p.handle || "owner"} reads: ${strip.text} ${strip.action ?? ""}`);
      }
      p.showing = now;
    }
  };
  /** Everybody who is there hears of a new version. */
  const news = async () => {
    for (let last = -1; last !== server.calls.length;) {
      last = server.calls.length;
      const before = versions.length;
      for (const p of people) if (p.page && !p.away) await p.page.heard();
      if (before === versions.length) break;
    }
    look();
  };
  /** Another line in place of one in `body`; written once it is somewhere. */
  const write = (who: string, body: string) => {
    const line = `${who || "owner"}${++words}`;
    const { was, next } = lineIn(body, line, random);
    return { body: next, written: () => void (over.add(was), by.set(line, who)) };
  };
  const open = async (p: One) => {
    if (p.page || p.away) return;
    p.page = await app.open(p.person);
    p.showing = "";
    await news();
  };
  const close = async (p: One, how: "leave" | "close") => {
    const { page } = p;
    p.page = undefined;
    p.showing = "";
    await page?.[how]();
    await news();
  };
  const act = async (p: One, what: number) => {
    if (what < 5) {
      if (!p.page) await open(p);
      if (!p.page) return;
      const { body, written } = write(p.handle, p.page.body());
      written();
      p.page.type(body);
    } else if (what < 7) await p.page?.pause();
    else if (what < 9) await close(p, "leave");
    else if (what === 9) await close(p, "close");
    else if (what === 10) p.page?.ok();
    else if (what === 11) await open(p);
    else {
      p.away = !p.away;
      if (!p.away) await app.send(p.person);
    }
    log.push(`${what} ${shown(p)} · v${versions.length} ${inOne(server.text("t_1"))}`);
    await news();
  };
  const agent = async () => {
    const { body, written } = write("agent", versions.at(-1)!.body);
    if (server.agentPost("t_1", body)) written();
    log.push(`agent: v${versions.length} ${inOne(server.text("t_1"))}`);
    await news();
  };
  return { server, people, open, close, act, agent, outcome: () => ({ ...judge({ versions, by, over, said, handles }), log }) };
}

/** What went wrong in one order; empty when all is as it must be. told: how many lines somebody was told of;
 * alone: of how many nobody was, in a version the server kept by itself. */
export async function together(
  app: TogetherApp,
  handles: [string, string],
  seed: number,
): Promise<{ wrong: string[]; told: number; alone: number; log: string[] }> {
  const random = rng(seed);
  const { server, people, open, close, act, agent, outcome } = room(app, handles, random);
  for (const p of people) await open(p);
  for (let n = 5 + random(9); n; n--) await (random(5) ? act(people[random(2)]!, random(13)) : agent());
  // Everybody is back, what waits goes out, and each opens the note until it has nothing more to say.
  for (const p of people) p.away = false;
  for (const p of people) {
    await close(p, "leave");
    await app.send(p.person);
  }
  server.idle();
  for (let round = 0; round < 5; round++)
    for (const p of people) {
      await open(p);
      await close(p, "leave");
    }
  return outcome();
}

/** Many orders. Gives what went wrong, how often, with the first order of each kind. */
export async function manyTogether(app: (seed: number) => TogetherApp, handles: [string, string], from: number, orders: number) {
  const kinds: Record<string, number> = {};
  const first: string[] = [];
  let told = 0;
  let alone = 0;
  for (let seed = from; seed < from + orders; seed++) {
    const out = await together(app(seed), handles, seed);
    told += out.told;
    alone += out.alone;
    for (const w of out.wrong) {
      const kind = w.replace(/\d+(,\d+)*/g, "#").replace(/lea|mai|owner|agent/g, "somebody");
      if (!kinds[kind]) first.push(`order ${seed}: ${w}\n${out.log.join("\n")}`);
      kinds[kind] = (kinds[kind] ?? 0) + 1;
    }
  }
  return { kinds, told, alone, first };
}
