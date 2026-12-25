// What this browser keeps of canvases while it is being sent: written to meanwhile, by a tab that is killed, by another
// page, or forgotten because the person signed out.
import { createClient } from "@cadenza/app-transport";
import { noteServer } from "@cadenza/app-state/test/notes";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { keepUnsentNote, unsentNotes } from "../../../app/keptNotes.ts";
import { forgetWords, hasUnsentNotes } from "../../../app/unsentWords.ts";
import { sendUnsentNotes, type KeptNote } from "./noteSending.ts";
import { NoteSession, SAVE_AFTER_MS, startNote } from "./noteSession.ts";
import { paper } from "./test/paper.ts";

let ids = 0;
const settle = async () => {
  await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
};

beforeEach(() => {
  vi.useFakeTimers();
  forgetWords();
  ids = 0;
});
afterEach(() => vi.useRealTimers());

/** navigator.locks for tabs of one browser: a killed tab's locks are free again. */
function tabLocks() {
  const held = new Set<string>();
  const request = async (name: string, _: unknown, f: (lock: object | null) => unknown) => {
    if (held.has(name)) return f(null);
    held.add(name);
    try {
      return await f({ name });
    } finally {
      held.delete(name);
    }
  };
  vi.stubGlobal("navigator", { locks: { request } });
  return held;
}

describe("text stored while an earlier one is being sent", () => {
  // A browser without locks, as over plain HTTP; a test that needs them has them.
  beforeEach(() => void vi.stubGlobal("navigator", {}));
  afterEach(() => vi.unstubAllGlobals());

  /** A server whose saves wait for the test. */
  function slow() {
    const server = noteServer();
    const waiting: (() => void)[] = [];
    let hold = false;
    const fetch: typeof globalThis.fetch = async (input, init) => {
      if (hold && init?.method === "POST") await new Promise<void>((go) => waiting.push(go));
      return server.fetch(input, init);
    };
    const client = createClient({ fetch });
    return { server, client, hold: (on: boolean) => void (hold = on), answer: () => waiting.splice(0).forEach((go) => go()) };
  }

  const tab = async (client: ReturnType<typeof createClient>, at: { artifactId?: string } = {}) => {
    const start = await startNote(client, "home", at, () => `kept${++ids}`);
    const p = paper(`${start.text.title}\n${start.text.body}`);
    const session = new NoteSession({ scope: "home", paper: p, show: () => undefined }, start);
    return {
      session,
      paper: p,
      type(text: string) {
        p.value = text;
        session.changed();
      },
    };
  };

  const everywhere = (server: ReturnType<typeof noteServer>) =>
    [
      ...[...server.drafts.values()].map((d) => d.body),
      ...[...server.notes.keys()].flatMap(server.versions),
      ...unsentNotes<KeptNote>("home").map((n) => n.entry.kept.text.body),
    ].join("\n");

  it("sends what a tab stored before it was killed, not what was there when the pass began", async () => {
    const held = tabLocks();
    const { server, client, hold, answer } = slow();
    const a = await tab(client);
    const never = createClient({ fetch: () => new Promise(() => undefined) });
    const b = await tab(never);
    server.state.down = true;
    a.type("A\nfirst note");
    a.session.close();
    b.type("B\nsecond note");
    await vi.advanceTimersByTimeAsync(300);
    server.state.down = false;
    hold(true);
    const pass = sendUnsentNotes(client, "home");
    await vi.advanceTimersByTimeAsync(0);
    // While the first is on its way: more words in the second, stored, and its tab is killed.
    b.type("B\nsecond note unique");
    await vi.advanceTimersByTimeAsync(300);
    held.delete("cadenza.note.kept2");
    hold(false);
    answer();
    await pass;
    expect(everywhere(server)).toContain("second note unique");
    expect(server.text("t_1") + server.text("t_2")).toContain("second note unique");
    expect(hasUnsentNotes()).toBe(false);
  });

  it("leaves alone what an open editor stored meanwhile, in a browser without locks", async () => {
    const { server, client, hold, answer } = slow();
    const never = createClient({ fetch: () => new Promise(() => undefined) });
    const a = await tab(never);
    a.type("A\nwords");
    await vi.advanceTimersByTimeAsync(300);
    hold(true);
    const pass = sendUnsentNotes(client, "home");
    await vi.advanceTimersByTimeAsync(0);
    a.type("A\nwords unique");
    await vi.advanceTimersByTimeAsync(300);
    hold(false);
    answer();
    await pass;
    expect(unsentNotes<KeptNote>("home").map((n) => n.entry.kept.text.body)).toEqual(["words unique"]);
    expect(await sendUnsentNotes(client, "home")).toBe(0);
    expect(everywhere(server)).toContain("words unique");
  });

  it("two pages that took up one stored text without locks don't write over each other's", async () => {
    const { server } = slow();
    server.note("t_1", "base");
    const never = createClient({
      fetch: (input, init) => (init?.method === "POST" ? new Promise(() => undefined) : server.fetch(input, init)),
    });
    const a = await tab(never, { artifactId: "t_1" });
    a.type("T\nbase\nfrom a");
    await vi.advanceTimersByTimeAsync(300);
    const b = await tab(never, { artifactId: "t_1" });
    a.type("T\nbase\nfrom a\nmore a");
    await vi.advanceTimersByTimeAsync(300);
    b.type("T\nbase\nfrom a\nmore b");
    await vi.advanceTimersByTimeAsync(300);
    expect(everywhere(server)).toContain("more a");
    expect(everywhere(server)).toContain("more b");
  });

  it("a note opened again starts from the text as it is once its place is free", async () => {
    const { server, client, hold, answer } = slow();
    server.note("t_1", "base");
    const never = createClient({
      fetch: (input, init) => (init?.method === "POST" ? new Promise(() => undefined) : server.fetch(input, init)),
    });
    const older = await tab(never, { artifactId: "t_1" });
    const newer = new NoteSession(
      { scope: "home", paper: paper("T\nbase\nnewer"), show: () => undefined },
      { ...(await startNote(never, "home", { artifactId: "t_1" }, () => "own")) },
    );
    older.type("T\nolder\nbase");
    await vi.advanceTimersByTimeAsync(300);
    vi.setSystemTime(Date.now() + 5);
    newer.changed();
    newer.store();
    hold(true);
    const opening = tab(client, { artifactId: "t_1" });
    await vi.advanceTimersByTimeAsync(0);
    const raw = unsentNotes<KeptNote>("home").at(-1)!;
    keepUnsentNote("own", { ...raw.entry, kept: { ...raw.entry.kept, text: { ...raw.entry.kept.text, body: "base\nnewer unique" } } });
    hold(false);
    answer();
    const page = await opening;
    await settle();
    expect(page.paper.value).toContain("newer unique");
    expect(server.text("t_1")).toContain("newer unique");
  });
});

describe("signed out while a save is on its way", () => {
  /** Two accounts of one server; the browser's session says which one a request is for. */
  function accounts() {
    const first = noteServer();
    const second = noteServer();
    let now = first;
    const client = createClient({ fetch: (input, init) => now.fetch(input, init) });
    const change = () => {
      forgetWords();
      now = second;
    };
    return { first, second, client, change };
  }
  beforeEach(() => void vi.stubGlobal("navigator", {}));
  afterEach(() => vi.unstubAllGlobals());
  const asked = (server: ReturnType<typeof noteServer>) => server.calls.map((c) => `${c.method} ${c.path}`);

  for (const how of ["an open page", "the background"])
    it(`${how} asks nothing more, and writes nothing for the next account`, async () => {
      const { first, second, client, change } = accounts();
      first.note("t_1", "base");
      const start = await startNote(client, "home", { artifactId: "t_1" }, () => `kept${++ids}`);
      const p = paper("T\nbase");
      const session = new NoteSession({ scope: "home", paper: p, show: () => undefined }, start);
      p.value = "T\nbase\nfirst account";
      session.changed();
      if (how === "the background") session.close();
      first.state.before = () => {
        first.agentPost("t_1", "base\nagent");
        change();
      };
      if (how === "the background") await sendUnsentNotes(client, "home");
      await settle();
      await vi.advanceTimersByTimeAsync(120_000);
      expect(first.saves().length).toBe(1);
      expect(asked(second)).toEqual([]);
      expect(hasUnsentNotes()).toBe(false);
    });

  it("doesn't ask the next account to keep a version", async () => {
    const { first, second, client, change } = accounts();
    first.note("t_1", "base");
    const start = await startNote(client, "home", { artifactId: "t_1" }, () => `kept${++ids}`);
    const p = paper("T\nbase");
    const session = new NoteSession({ scope: "home", paper: p, show: () => undefined }, start);
    p.value = "T\nbase\nmore";
    session.changed();
    session.close();
    first.state.before = change;
    await sendUnsentNotes(client, "home");
    expect(asked(second)).toEqual([]);
  });
});
