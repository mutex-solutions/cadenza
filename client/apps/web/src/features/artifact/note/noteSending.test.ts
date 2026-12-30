// What this browser keeps of canvases while it is being sent: written to meanwhile, by a tab that is killed, by another
// page, or forgotten because the person signed out.
import { createClient } from "@cadenza/app-transport";
import { NoteHold } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { SourceTokens } from "@cadenza/app-state/web";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { keepUnsentNote, unsentNotes } from "../../../app/keptNotes.ts";
import { enterSource } from "../../../app/unsentStore.ts";
import { forgetWords, hasUnsentNotes } from "../../../app/unsentWords.ts";
import { sendAllUnsentNotes, sendUnsentNotes, stillHere, untilForgotten, type KeptNote } from "./noteSending.ts";
import { NoteSession, SAVE_AFTER_MS } from "./noteSession.ts";
import { startNote } from "./noteStart.ts";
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

/** The browser's storage with one of its steps as the test wants it. */
function storageWith(step: { setItem?: (real: Storage, k: string, v: string) => void; removeItem?: (real: Storage, k: string) => void }) {
  const real = localStorage;
  const get = (_: Storage, name: string | symbol) => {
    const own = step[name as keyof typeof step] as ((real: Storage, ...args: string[]) => void) | undefined;
    if (own) return (...args: string[]) => own(real, ...args);
    const value: unknown = Reflect.get(real, name);
    return typeof value === "function" ? (value.bind(real) as unknown) : value;
  };
  vi.stubGlobal("localStorage", new Proxy(real, { get }));
}

it("still lets the older editor save drafts to a source without notes", async () => {
  const server = noteServer(({ path }) => (path === "/api/v1/version" ? { body: { features: ["editing"] } } : undefined));
  expect(await stillHere(createClient({ fetch: server.fetch }), "older")).toBe(true);
});

it("leaves the words of a note that was closed to the person for them, also once they may edit it again", async () => {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  const text = (body: string) => ({ title: "Trip", body, files: [] });
  const keep = (id: string, closed?: true) => {
    const member = { handle: "long", name: "Long" };
    const state = { artifactId: id, newId: `d_${id}`, revision: 0, baseVersion: 1, base: text("one"), member };
    keepUnsentNote(id, {
      scope: "home",
      note: `a:${id}`,
      at: Date.now(),
      kept: { text: text("one\nmine"), state, ...(closed && { closed }) },
    });
  };
  keep("t_1", true);
  keep("t_2");
  await sendUnsentNotes(client, "home");
  const saves = server.calls.filter((c) => c.method === "POST" && c.path.endsWith("/note")).map((c) => c.path);
  expect(saves).toEqual(["/api/v1/artifacts/t_2/note"]);
  expect(unsentNotes<KeptNote>("home").map((n) => n.editor)).toContain("t_1");
});

describe("text stored while an earlier one is being sent", () => {
  // A browser without locks, as over plain HTTP; a test that needs them has them.
  beforeEach(() => void vi.stubGlobal("navigator", {}));
  afterEach(() => vi.unstubAllGlobals());

  function keepMemberWords(id: string, at: number, scope = "home") {
    const base = { title: "T", body: "one", files: [] };
    const member = { handle: "lea", name: "Lea" };
    const state = { artifactId: id, newId: `d_${id}`, revision: 0, baseVersion: 1, base, member };
    keepUnsentNote(id, { scope, note: `a:${id}`, at, kept: { text: { ...base, body: "mine" }, state } });
  }

  it.each([0, -86_400_000])("pauses only the source that limited closed notes, with the clock set by %d ms meanwhile", async (jump) => {
    let posts = 0;
    const home = noteServer(({ method }) =>
      method === "POST" && ++posts === 1
        ? { status: 429, body: { error: { kind: "rate_limited", message: "wait", retry_after: 42 } } }
        : undefined,
    );
    const other = noteServer(({ path }) => (path === "/api/v1/version" ? { body: { features: ["notes"] } } : undefined));
    home.note("t_1", "one");
    home.note("t_2", "one");
    other.note("t_3", "one");
    keepMemberWords("t_1", 1);
    keepMemberWords("t_2", 2);
    keepMemberWords("t_3", 3, "other");
    const client = createClient({ fetch: home.fetch });
    const sendAll = () =>
      sendAllUnsentNotes(client, {
        getState: () => ({ sources: [{ source: { id: "other" } }] }),
        scope: () => ({ client: createClient({ fetch: other.fetch }) }),
      });
    await sendAll();
    expect(home.memberSaves()).toHaveLength(1);
    expect(other.memberSaves()).toHaveLength(1);
    vi.setSystemTime(Date.now() + jump);
    await vi.advanceTimersByTimeAsync(41_000);
    await sendAll();
    expect(home.memberSaves()).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(1000);
    await sendAll();
    expect(home.memberSaves()).toHaveLength(3);
  });

  it("keeps refused words out of later sends even when storage is full at refusal", async () => {
    const server = noteServer(({ path }) => (path === "/api/v1/version" ? { body: { features: ["notes", "share"] } } : undefined));
    const client = createClient({ fetch: server.fetch });
    keepMemberWords("t_1", 1);
    storageWith({
      setItem(real, k, v) {
        if (v.length > (real.getItem(k)?.length ?? 0)) throw new DOMException("full", "QuotaExceededError");
        real.setItem(k, v);
      },
    });
    // The missing note refuses the save. Later it is shared again and the browser has space.
    await sendUnsentNotes(client, "home");
    expect(server.memberSaves()).toHaveLength(1);
    vi.unstubAllGlobals();
    server.note("t_1", "one");
    await sendUnsentNotes(client, "home");
    expect(server.versions("t_1")).toEqual(["one"]);
    expect(hasUnsentNotes()).toBe(true);
  });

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

  it("keeps a late refusal when leaving an editor without locks", async () => {
    const server = noteServer();
    keepMemberWords("t_1", 1);
    const client = createClient({ fetch: server.fetch });
    const page = await tab(client, { artifactId: "t_1" });
    const leaving = page.session.leave();
    page.session.close();
    await leaving;
    server.note("t_1", "one");
    await sendUnsentNotes(client, "home");
    expect(server.versions("t_1")).toEqual(["one"]);
    expect(hasUnsentNotes()).toBe(true);
  });

  it("respects an outbox refusal in a live editor without locks", async () => {
    const server = noteServer();
    const client = createClient({ fetch: server.fetch });
    keepMemberWords("t_1", 1);
    server.state.down = true;
    const page = await tab(client, { artifactId: "t_1" });
    await settle();
    server.state.down = false;
    await sendUnsentNotes(client, "home");
    expect(unsentNotes<KeptNote>("home")[0]?.entry.kept.closed).toBe(true);
    server.note("t_1", "one");
    await page.session.leave();
    expect(server.versions("t_1")).toEqual(["one"]);
    expect(page.paper.readOnly).toBe(true);
  });

  it("rechecks a refusal from another tab while sending the earlier note", async () => {
    tabLocks();
    const { server, client, hold, answer } = slow();
    server.note("t_1", "one");
    keepMemberWords("t_1", 1);
    keepMemberWords("t_2", 2);
    hold(true);
    const pass = sendUnsentNotes(client, "home");
    await vi.advanceTimersByTimeAsync(0);
    // A second tab sends the other note, which is no longer shared.
    await sendUnsentNotes(createClient({ fetch: server.fetch }), "home", "a:t_2");
    expect(unsentNotes<KeptNote>("home").find((n) => n.editor === "t_2")?.entry.kept.closed).toBe(true);
    server.note("t_2", "one");
    hold(false);
    answer();
    await pass;
    expect(server.versions("t_1")).toEqual(["one", "mine"]);
    expect(server.versions("t_2")).toEqual(["one"]);
  });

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

  it("words stored just before a sent text is removed stay, also when their tab closes", async () => {
    const { server, client } = slow();
    const never = createClient({ fetch: () => new Promise(() => undefined) });
    const a = await tab(never);
    a.type("A\nold");
    await vi.advanceTimersByTimeAsync(300);
    // The sender has seen that its text is still the stored one, and is about to remove it.
    let wrote = false;
    storageWith({
      removeItem(real, k) {
        if (!wrote) {
          wrote = true;
          a.type("A\nold lateUnique");
          a.session.store();
        }
        real.removeItem(k);
      },
    });
    await sendUnsentNotes(client, "home");
    expect(wrote).toBe(true);
    // The tab is killed here. Its last words are in the browser, and the next pass sends them.
    expect(unsentNotes<KeptNote>("home").map((n) => n.entry.kept.text.body)).toEqual(["old lateUnique"]);
    expect(await sendUnsentNotes(client, "home")).toBe(0);
    expect(server.text("t_1")).toContain("old lateUnique");
    expect(hasUnsentNotes()).toBe(false);
  });

  it("words stored just as another tab forgets everything are not sent for the next person", async () => {
    const a = await tab(createClient({ fetch: () => new Promise(() => undefined) }));
    a.type("A\nprivate old");
    a.session.store();
    let pending: [string, string] | undefined;
    let crossed = false;
    storageWith({
      setItem(real, k, v) {
        if (!crossed && k.includes("/note/")) {
          pending = [k, v];
          // Another tab changes the account after the editor looked whether its person is still here.
          forgetWords();
        } else real.setItem(k, v);
      },
      removeItem(real, k) {
        if (pending && k.includes("/note/")) {
          // The editor writes after the other tab listed what to delete, and before it deletes.
          real.setItem(...pending);
          pending = undefined;
          crossed = true;
        }
        real.removeItem(k);
      },
    });
    a.type("A\nprivate updated");
    a.session.store();
    expect(crossed).toBe(true);
    const next = slow();
    await sendUnsentNotes(next.client, "home");
    expect([...next.server.drafts.values()].map((d) => d.body)).toEqual([]);
    // What is left of them waits for nobody, and goes when this person signs out.
    expect(hasUnsentNotes()).toBe(false);
    forgetWords();
    expect(Object.keys(localStorage).filter((k) => k.includes("/note/"))).toEqual([]);
  });

  /** A browser with room for what is there already and nothing more. */
  const full = (removeItem = (real: Storage, k: string) => real.removeItem(k)) =>
    storageWith({
      setItem(real, k, v) {
        if (real.getItem(k) === null) throw new DOMException("full", "QuotaExceededError");
        real.setItem(k, v);
      },
      removeItem,
    });

  it("without locks a full browser says that the newest words are not kept, until they are sent", async () => {
    const { server, client } = slow();
    server.state.down = true;
    const a = await tab(client);
    a.type("A\nold");
    a.session.store();
    full();
    a.type("A\nold and new");
    expect(a.session.wouldLose()).toBe(true);
    expect(unsentNotes<KeptNote>("home").map((n) => n.entry.kept.text.body)).toEqual(["old"]);
    server.state.down = false;
    await a.session.flush();
    expect(a.session.wouldLose()).toBe(false);
    expect(everywhere(server)).toBe("old and new");
  });

  it("without locks a full browser never says it kept words that go as older ones are sent", async () => {
    const a = await tab(createClient({ fetch: () => new Promise(() => undefined) }));
    a.type("A\nfirstText");
    a.session.store();
    let warned: boolean | undefined;
    full((real, k) => {
      if (warned === undefined) {
        a.type("A\nlaterText");
        warned = a.session.wouldLose();
      }
      real.removeItem(k);
    });
    const { server, client } = slow();
    await sendUnsentNotes(client, "home");
    expect(warned).toBe(true);
    expect(everywhere(server)).toContain("firstText");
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

  it("two pages that take up the text of a closed one without locks each keep their own words", async () => {
    const { server, client } = slow();
    server.note("t_1", "base");
    const never = createClient({
      fetch: (input, init) => (init?.method === "POST" ? new Promise(() => undefined) : server.fetch(input, init)),
    });
    const crashed = await tab(never, { artifactId: "t_1" });
    crashed.type("T\nbase\ncrashed");
    await vi.advanceTimersByTimeAsync(300);
    // The browser opens both its tabs again before either has stored anything.
    const [b, c] = await Promise.all([tab(never, { artifactId: "t_1" }), tab(never, { artifactId: "t_1" })]);
    b.type("T\nbase\ncrashed\nmore b");
    c.type("T\nbase\ncrashed\nmore c");
    await vi.advanceTimersByTimeAsync(300);
    const kept = unsentNotes<KeptNote>("home").map((n) => n.entry.kept.text.body);
    expect(kept).toContain("base\ncrashed\nmore b");
    expect(kept).toContain("base\ncrashed\nmore c");
    expect(await sendUnsentNotes(client, "home")).toBe(0);
    expect(server.text("t_1").split("\n").sort()).toEqual(["base", "crashed", "more b", "more c"]);
  });

  it("without locks a refused text is named once, also when its open page stores it again", async () => {
    const refusing = createClient({
      fetch: async () => new Response(JSON.stringify({ error: { kind: "invalid", message: "the title is too long" } }), { status: 400 }),
    });
    const never = createClient({ fetch: () => new Promise(() => undefined) });
    // This page remembers whom it named: an editor of its own, or it is passed over in the tests after this one.
    ids = 900;
    const a = await tab(never);
    const said: string[] = [];
    for (const text of ["Long title\none", "Long title\none two", "Long title\none two three"]) {
      a.type(text);
      await vi.advanceTimersByTimeAsync(300);
      expect(unsentNotes("home").length).toBe(1);
      await sendUnsentNotes(refusing, "home", undefined, (m) => said.push(m));
    }
    expect(said.length).toBe(1);
  });

  it("a closed page whose save fails late leaves no old copy beside the page that went on from its text", async () => {
    const { server, client } = slow();
    server.note("t_1", "base");
    let fail = () => {};
    const away = new Promise<never>((_, no) => (fail = () => no(new TypeError("network"))));
    const late = createClient({ fetch: (input, init) => (init?.method === "POST" ? away : server.fetch(input, init)) });
    const a = await tab(late, { artifactId: "t_1" });
    a.type("T\nbase\nfrom a");
    await settle();
    a.session.close();
    const start = await startNote(client, "home", { artifactId: "t_1" });
    fail();
    await vi.advanceTimersByTimeAsync(0);
    const p = paper(`${start.text.title}\n${start.text.body}`);
    const b = new NoteSession({ scope: "home", paper: p, show: () => undefined }, start);
    await b.flush();
    expect(server.text("t_1")).toBe("base\nfrom a");
    expect(unsentNotes("home")).toEqual([]);
  });

  it("a note opened again starts from the text as it is once its place is free", async () => {
    const { server, client, hold, answer } = slow();
    server.note("t_1", "base");
    const never = createClient({
      fetch: (input, init) => (init?.method === "POST" ? new Promise(() => undefined) : server.fetch(input, init)),
    });
    const older = await tab(never, { artifactId: "t_1" });
    const own = paper("T\nbase\nnewer");
    const newer = new NoteSession(
      { scope: "home", paper: own, show: () => undefined },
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
    own.value = "T\nbase\nnewer unique";
    newer.changed();
    newer.store();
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

it("somebody else signs in to the source in another tab after a save is made and before it goes: nothing is sent", async () => {
  const seen: unknown[] = [];
  const id = "second.example";
  const baseUrl = `https://${id}`;
  const fetch: typeof globalThis.fetch = async (input, init) => {
    seen.push([String(input), new Headers(init?.headers).get("Authorization")]);
    return new Response("{}", { status: 503 });
  };
  const tab = () => new SourceTokens({ shelf: localStorage, now: () => 1000, fetch });
  const [one, two] = [tab(), tab()];
  enterSource(id, "one");
  one.set(id, { access: "first", refresh: "r1", expiresAt: 900_000 });
  const client = createClient({ baseUrl, token: () => one.token(id), session: () => one.session(id, baseUrl) });
  const hold = new NoteHold(untilForgotten(client, id), { onlyYou: true });
  const saving = hold.save({ title: "title", body: "first private", files: [] }).catch(() => undefined);
  enterSource(id, "two");
  two.set(id, { access: "second", refresh: "r2", expiresAt: 900_000 });
  await saving;
  expect(seen).toEqual([]);
});

it("opening a new note respects the wait for earlier closed notes", async () => {
  const server = noteServer(({ method }) =>
    method === "POST" ? { status: 429, body: { error: { kind: "rate_limited", message: "wait", retry_after: 42 } } } : undefined,
  );
  const client = createClient({ fetch: server.fetch });
  for (const id of ["first", "second"]) {
    const state = new NoteHold(client, {}).snapshot();
    const text = { title: id, body: "mine", files: [] };
    keepUnsentNote(id, { scope: "home", note: `d:${state.newId}`, at: 1, kept: { state, text } });
  }
  const page = await startNote(client, "home", {});
  page.release();
  await sendUnsentNotes(client, "home");
  expect(server.saves()).toHaveLength(1);
  expect(unsentNotes("home")).toHaveLength(2);
});
