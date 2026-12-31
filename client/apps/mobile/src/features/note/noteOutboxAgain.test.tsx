// When a note that waits on this phone is tried again by itself: a send can lose the line while the feed goes on, and
// the app can start without the server and never be told "offline".
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { AppState } from "react-native";
import { NoteHold } from "@cadenza/app-state";
import { noteServer, type Call } from "@cadenza/app-state/test/notes";
import { createClient } from "@cadenza/app-transport";
import type { SourceConn } from "../../app/connections";
import { notesFeatureKey } from "../../lib/storeKeys";
import { noteMocks } from "../../test/noteMocks";
import { openNotes } from "./openNotes";
import { useNoteOutbox } from "./useNoteOutbox";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);

const SECOND = 1000;
const MINUTE = 60 * SECOND;
const HOUR = 60 * MINUTE;
const T = (body: string) => ({ title: "Trip", body, files: [] });
const pass = (ms: number) => act(async () => jest.advanceTimersByTimeAsync(ms));

/** The timers set now, without those of no length that React leaves behind. */
const timers = () => (jest.advanceTimersByTime(0), jest.getTimerCount());

const heard = new Set<(s: string) => void>();
async function app(state: "active" | "background") {
  (AppState as { currentState: string }).currentState = state;
  await act(async () => heard.forEach((f) => f(state)));
}

let made = 0;
/** One source with the server behind it. Every request that leaves the phone is counted, also one that gets no answer. */
function source(id: string) {
  const says = {
    refuse: undefined as ((c: Call) => { status: number; body: unknown } | undefined) | undefined,
    /** What a proxy answers a save with in the server's place: a page of its own. */
    proxy: undefined as { status: number; retryAfter?: number; until?: number } | undefined,
  };
  const server = noteServer((call) => says.refuse?.(call));
  const asked: number[] = [];
  let connection = "live";
  const listeners = new Set<() => void>();
  const client = createClient({
    fetch: (...args) => {
      asked.push(Date.now());
      const { proxy } = says;
      if (proxy && Date.now() < (proxy.until ?? Infinity) && args[1]?.method === "POST") {
        const headers = proxy.retryAfter ? { "Retry-After": String(proxy.retryAfter) } : undefined;
        return Promise.resolve(new Response("<h1>Bad gateway</h1>", { status: proxy.status, headers }));
      }
      return server.fetch(...args);
    },
  });
  const conn = {
    signedIn: true,
    source: { id, name: id },
    client,
    sync: { getState: () => ({ connection }), subscribe: (f: () => void) => (listeners.add(f), () => listeners.delete(f)) },
  } as unknown as SourceConn;
  noteMocks.flags.set(notesFeatureKey(id), "1");
  const store = () => noteMocks.notes.of(id);
  return {
    server,
    says,
    asked,
    conn,
    /** Leaves a note on the phone, as its page did without a connection. */
    async wrote(key: string, body = key, at: ConstructorParameters<typeof NoteHold>[1] = {}) {
      const n = ++made;
      const hold = new NoteHold(client, at, (size) => new Uint8Array(size).map((_, i) => (i < 4 ? n >> (8 * i) : 7)));
      await store().put({ key, text: T(body), updatedAt: n, unsent: true, state: hold.snapshot(), artifactId: at.artifactId });
    },
    async feed(next: string) {
      connection = next;
      await act(async () => listeners.forEach((f) => f()));
    },
    waiting: async () => (await store().list()).filter((r) => r.unsent).map((r) => r.key),
    /** Every version the server has, of all notes. */
    versions: () => [...server.notes.values()].flatMap((n) => n.versions.map((v) => v.body)),
  };
}
type Source = ReturnType<typeof source>;

const start = (...sources: Source[]) =>
  renderHook(({ conns }: { conns: Record<string, SourceConn> }) => useNoteOutbox(conns), {
    initialProps: { conns: Object.fromEntries(sources.map((s) => [s.conn.source.id, s.conn])) },
  });

/** The seconds between the tries. */
const pauses = (asked: number[]) => asked.slice(1).map((at, i) => (at - asked[i]!) / SECOND);

beforeEach(() => {
  noteMocks.reset();
  heard.clear();
  (AppState as { currentState: string }).currentState = "active";
  jest.mocked(AppState.addEventListener).mockImplementation(((_: string, f: (s: string) => void) => {
    heard.add(f);
    return { remove: () => heard.delete(f) };
  }) as never);
  jest.useFakeTimers();
});
afterEach(() => void jest.useRealTimers());

describe.each([2, 30])("within %i minutes", (minutes) => {
  it("sends a note whose send alone lost the line, while the feed goes on", async () => {
    const s = source("home");
    await s.wrote("n1", "pack");
    s.server.state.down = true;
    await start(s);
    await pass(0);
    s.server.state.down = false;
    await pass(minutes * MINUTE);
    expect(s.versions()).toEqual(["pack"]);
  });

  it("sends a note after a start without the server that was never told as offline", async () => {
    const s = source("home");
    await s.wrote("n1", "pack");
    await s.feed("connecting");
    s.server.state.down = true;
    await start(s);
    await pass(100);
    s.server.state.down = false;
    await s.feed("polling");
    await pass(minutes * MINUTE);
    expect(s.versions()).toEqual(["pack"]);
  });
});

it("asks a server that is away for an hour less and less often, and starts small again only after something was sent", async () => {
  const s = source("home");
  await s.wrote("n1", "one");
  s.server.state.down = true;
  await start(s);
  await pass(HOUR);
  expect(pauses(s.asked).slice(0, 6)).toEqual([2, 4, 8, 16, 30, 30]);
  expect(Math.max(...pauses(s.asked))).toBe(30);
  expect(s.asked).toHaveLength(124);
  // In front again is a try at once, and no reason to begin with short pauses again.
  await app("background");
  s.asked.length = 0;
  await app("active");
  await pass(MINUTE);
  expect(pauses(s.asked)).toEqual([30, 30]);

  s.server.state.down = false;
  await pass(MINUTE);
  expect(s.versions()).toEqual(["one"]);
  s.server.state.down = true;
  await s.wrote("n2", "two");
  s.asked.length = 0;
  await app("active");
  await pass(14 * SECOND);
  expect(pauses(s.asked)).toEqual([2, 4, 8]);
});

it("sets no timer and asks nothing while no note waits", async () => {
  const s = source("home");
  await start(s);
  await pass(HOUR);
  expect(timers()).toBe(0);
  expect(s.asked).toEqual([]);
});

it("runs no timer behind another app, and tries once at once in front again", async () => {
  const s = source("home");
  await s.wrote("n1", "pack");
  s.server.state.down = true;
  await start(s);
  await pass(5 * SECOND);
  await app("background");
  expect(timers()).toBe(0);
  s.asked.length = 0;
  await pass(HOUR);
  expect(s.asked).toEqual([]);
  await app("active");
  await pass(0);
  expect(s.asked).toHaveLength(1);
});

it("sets no timer for a send that ends after the app went behind another one", async () => {
  const s = source("home");
  await s.wrote("n1", "pack");
  let fail = () => {};
  jest
    .spyOn(s.conn.client, "call")
    .mockImplementationOnce(() => new Promise((_, no) => (fail = () => no(new TypeError("network")))) as never);
  await start(s);
  await pass(0);
  await app("background");
  await act(async () => fail());
  expect(timers()).toBe(0);
  await app("active");
  await pass(0);
  expect(s.versions()).toEqual(["pack"]);
});

describe("after a send that lost the line, nothing more goes out", () => {
  const lost = async () => {
    const s = source("home");
    await s.wrote("n1", "pack");
    s.server.state.down = true;
    const { rerender } = await start(s);
    await pass(0);
    s.server.state.down = false;
    s.asked.length = 0;
    return { s, rerender };
  };

  it("once the person signed out", async () => {
    const { s, rerender } = await lost();
    await rerender({ conns: { home: { ...s.conn, signedIn: false } } });
    await pass(HOUR);
    expect([s.asked.length, timers()]).toEqual([0, 0]);
  });

  it("once the source was removed", async () => {
    const { s, rerender } = await lost();
    await noteMocks.notes.forget("home");
    await rerender({ conns: {} });
    await pass(HOUR);
    expect([s.asked.length, timers()]).toEqual([0, 0]);
  });

  it("as another person", async () => {
    const { s, rerender } = await lost();
    await noteMocks.notes.forget("home");
    const next = source("home");
    await rerender({ conns: { home: next.conn } });
    await pass(HOUR);
    expect([s.asked.length, next.asked.length, timers()]).toEqual([0, 0, 0]);
  });
});

describe("a refusal that needs the person is not tried again, and holds up no other note", () => {
  const gone = async (s: Source, left: string[], versions: string[]) => {
    await start(s);
    await pass(0);
    expect(timers()).toBe(0);
    const asked = s.asked.length;
    await pass(HOUR);
    expect(s.asked).toHaveLength(asked);
    expect(await s.waiting()).toEqual(left);
    expect(s.versions()).toEqual(versions);
  };

  it("an earlier draft that waits for a choice", async () => {
    const s = source("home");
    s.server.note("t_1", "one");
    s.server.oldDraft("d_old", "t_1", "of an older app");
    await s.wrote("n1", "mine", { artifactId: "t_1" });
    await s.wrote("n2", "two");
    await gone(s, ["n1"], ["one", "two"]);
  });

  it("a note the server refuses", async () => {
    const s = source("home");
    s.says.refuse = (c) =>
      (c.body as { body?: string } | undefined)?.body === "long"
        ? { status: 400, body: { error: { kind: "invalid", message: "too long" } } }
        : undefined;
    await s.wrote("n1", "long");
    await s.wrote("n2", "two");
    await gone(s, ["n1"], ["two"]);
  });

  it("a sign-in that ran out", async () => {
    const s = source("home");
    s.says.refuse = () => ({ status: 401, body: { error: { kind: "unauthorized", message: "Sign in" } } });
    await s.wrote("n1", "pack");
    await gone(s, ["n1"], []);
  });

  it("a server that is too old for notes", async () => {
    const s = source("home");
    s.says.refuse = (c) => (c.path === "/api/v1/version" ? { status: 200, body: { version: "0.3.4", features: ["editing"] } } : undefined);
    await s.wrote("n1", "pack");
    await gone(s, ["n1"], []);
  });
});

it.each([429, 503])("waits as long as the server asks with %i, also in front again and with its feed back", async (status) => {
  const s = source("home");
  const kind = status === 429 ? "rate_limited" : "unavailable";
  s.says.refuse = (c) => (c.method === "POST" ? { status, body: { error: { kind, message: "wait", retry_after: 90 } } } : undefined);
  await s.wrote("n1", "pack");
  await start(s);
  await pass(0);
  s.says.refuse = undefined;
  s.asked.length = 0;
  await pass(60 * SECOND);
  await app("background");
  await app("active");
  await s.feed("offline");
  await s.feed("live");
  await pass(30 * SECOND - 1);
  expect(s.asked).toEqual([]);
  await pass(1);
  expect(s.versions()).toEqual(["pack"]);
});

it("sends to one source while another is away", async () => {
  const [home, work] = [source("home"), source("work")];
  await home.wrote("n1", "to home");
  await work.wrote("n1", "to work");
  home.server.state.down = true;
  await start(home, work);
  await pass(MINUTE);
  expect(work.versions()).toEqual(["to work"]);
  const asked = work.asked.length;
  home.server.state.down = false;
  await pass(MINUTE);
  expect(home.versions()).toEqual(["to home"]);
  expect(work.asked).toHaveLength(asked);
});

it("makes one version of a note the server took before the line was lost", async () => {
  const s = source("home");
  await s.wrote("n1", "pack");
  s.server.state.loseAnswer = true;
  await start(s);
  await pass(0);
  expect(await s.waiting()).toEqual(["n1"]);
  await pass(HOUR);
  expect(await s.waiting()).toEqual([]);
  expect(s.versions()).toEqual(["pack"]);
  expect(s.server.notes.size).toBe(1);
});

it("leaves a note to its page when it is open by the next try", async () => {
  const s = source("home");
  await s.wrote("n1", "pack");
  s.server.state.down = true;
  await start(s);
  await pass(0);
  openNotes.add("home", "n1");
  s.server.state.down = false;
  s.asked.length = 0;
  await pass(HOUR);
  expect([s.asked.length, timers()]).toEqual([0, 0]);
  openNotes.remove("home", "n1", true);
  await pass(MINUTE);
  expect(s.versions()).toEqual(["pack"]);
});

it("goes on with the note that lost the line, and sends those before it once", async () => {
  const s = source("home");
  for (const key of ["a", "b", "c", "d", "e"]) await s.wrote(key);
  let saves = 0;
  s.says.refuse = (c) => {
    if (c.method === "POST" && c.path === "/api/v1/drafts" && ++saves === 3) throw new TypeError("network");
    return undefined;
  };
  await start(s);
  await pass(0);
  expect((await s.waiting()).sort()).toEqual(["c", "d", "e"]);
  expect(s.versions()).toEqual(["a", "b"]);
  await pass(2 * SECOND);
  expect(s.versions()).toEqual(["a", "b", "c", "d", "e"]);
  expect(await s.waiting()).toEqual([]);
});

/** A server that fails at saves: at all of them, or at those of one text. */
const failing =
  (status: number, only?: string, retry_after?: number) =>
  ({ method, body }: Call) =>
    method === "POST" && (!only || (body as { body?: string } | undefined)?.body === only)
      ? { status, body: { error: { kind: "internal", message: "failed", retry_after } } }
      : undefined;

/** The saves that left the phone. */
const saves = (s: Source) => s.server.calls.filter((c) => c.method === "POST" && c.path === "/api/v1/drafts").length;

describe("a server that answers with an error of its own", () => {
  it.each([500, 502, 503])("%i once: the note goes out after two seconds, with nobody doing anything", async (status) => {
    const s = source("home");
    await s.wrote("n1", "pack");
    s.says.refuse = failing(status);
    await start(s);
    await pass(0);
    s.says.refuse = undefined;
    await pass(2 * SECOND);
    expect(s.versions()).toEqual(["pack"]);
    expect(timers()).toBe(0);
  });

  it.each([500, 502, 503])("%i for an hour and for a day: the pauses grow to five minutes", async (status) => {
    const s = source("home");
    await s.wrote("n1", "pack");
    s.says.refuse = failing(status);
    await start(s);
    await pass(HOUR);
    const at = s.server.calls.length;
    expect(saves(s)).toBe(19);
    await pass(23 * HOUR);
    expect(saves(s)).toBe(295);
    expect(at).toBeLessThan(40);
  });

  it.each([502, 503, 522])("%i from a proxy: the pauses grow to five minutes too", async (status) => {
    const s = source("home");
    await s.wrote("n1", "pack");
    s.says.proxy = { status };
    await start(s);
    await pass(HOUR);
    expect(pauses(s.asked).filter((p) => p)).toEqual([2, 4, 8, 16, 32, 64, 128, 256, ...Array<number>(10).fill(300)]);
    s.says.proxy = undefined;
    await pass(5 * MINUTE);
    expect(s.versions()).toEqual(["pack"]);
  });

  it.each(["the server", "a proxy"])("waits as long as %s asks for, no longer and no shorter", async (who) => {
    const s = source("home");
    await s.wrote("n1", "pack");
    const wait = (status: number, seconds?: number) => {
      s.says.refuse = who === "a proxy" ? undefined : failing(status, undefined, seconds);
      s.says.proxy = who === "a proxy" ? { status, retryAfter: seconds } : undefined;
    };
    wait(503);
    await start(s);
    await pass(HOUR);
    // By now the pauses are five minutes long, and the server says that it is back in one.
    wait(503, 60);
    await pass(5 * MINUTE);
    s.asked.length = 0;
    await pass(5 * MINUTE);
    expect(s.asked.length).toBeGreaterThanOrEqual(5);
    expect(pauses(s.asked).filter((p) => p)).toEqual(Array<number>(4).fill(60));
    wait(503, 900);
    await pass(MINUTE);
    s.asked.length = 0;
    await app("background");
    await app("active");
    await pass(14 * MINUTE - SECOND);
    expect(s.asked).toEqual([]);
  });

  it("asks once for ten notes that wait, not once for each", async () => {
    const s = source("home");
    for (let i = 0; i < 10; i++) await s.wrote(`n${i}`);
    s.says.refuse = failing(500);
    await start(s);
    await pass(0);
    expect(saves(s)).toBe(1);
    await pass(HOUR);
    expect(saves(s)).toBe(19);
    s.says.refuse = undefined;
    await pass(5 * MINUTE);
    expect(s.versions().sort()).toEqual(Array.from({ length: 10 }, (_, i) => `n${i}`));
  });

  it.each([0, 4, 9])("sends nine notes beside one it always fails at, wherever that one stands (%i)", async (place) => {
    const s = source("home");
    const keys = Array.from({ length: 10 }, (_, i) => `n${i}`);
    for (const key of keys) await s.wrote(key);
    const bad = keys[place]!;
    s.says.refuse = failing(500, bad);
    await start(s);
    await pass(2 * SECOND);
    expect(s.versions().sort()).toEqual(keys.filter((k) => k !== bad));
    expect(await s.waiting()).toEqual([bad]);
    await pass(HOUR);
    // Each of the nine once, and the tenth again after longer and longer pauses.
    expect(saves(s)).toBeLessThanOrEqual(9 + 21);
    // A note left now doesn't wait for the long pause of the other one.
    await s.wrote("new");
    openNotes.waits("home");
    await pass(30 * SECOND);
    expect(s.versions()).toContain("new");
  });

  it("starts small again only after something was sent, also in front again", async () => {
    const s = source("home");
    await s.wrote("n1", "one");
    s.says.proxy = { status: 502 };
    await start(s);
    await pass(HOUR);
    await app("background");
    expect(timers()).toBe(0);
    s.asked.length = 0;
    await pass(HOUR);
    expect(s.asked).toEqual([]);
    await app("active");
    await pass(6 * MINUTE);
    expect(pauses(s.asked).filter((p) => p)).toEqual([300]);
  });

  it("without any answer it asks every 30 seconds at the most, also between errors, and goes on from there", async () => {
    const s = source("home");
    await s.wrote("n1", "pack");
    s.server.state.down = true;
    await start(s);
    await pass(10 * MINUTE);
    s.server.state.down = false;
    s.says.proxy = { status: 502 };
    await pass(30 * SECOND);
    s.asked.length = 0;
    await pass(4 * MINUTE);
    expect(pauses(s.asked).filter((p) => p)).toEqual([64, 128]);
    s.says.proxy = undefined;
    s.server.state.down = true;
    await pass(5 * MINUTE);
    s.asked.length = 0;
    await pass(2 * MINUTE);
    expect(pauses(s.asked)).toEqual([30, 30, 30]);
    s.server.state.down = false;
    await pass(30 * SECOND);
    expect(s.versions()).toEqual(["pack"]);
  });

  it("holds up no other source", async () => {
    const [home, work] = [source("home"), source("work")];
    await home.wrote("n1", "to home");
    await work.wrote("n1", "to work");
    home.says.refuse = failing(500);
    await start(home, work);
    await pass(HOUR);
    expect(work.versions()).toEqual(["to work"]);
    expect([saves(home), saves(work)]).toEqual([19, 1]);
    await work.wrote("n2", "again");
    openNotes.waits("work");
    await pass(2 * SECOND);
    expect(work.versions()).toEqual(["to work", "again"]);
  });
});

it("tries a note left after an outage in two seconds, also when another page ended the outage", async () => {
  const s = source("home");
  await s.wrote("n1", "one");
  s.server.state.down = true;
  await start(s);
  await pass(5 * MINUTE);
  // Its page sends it, and the outbox finds nothing left to do.
  openNotes.add("home", "n1");
  s.server.state.down = false;
  const store = noteMocks.notes.of("home");
  await store.put({ ...(await store.get("n1"))!, unsent: false });
  openNotes.remove("home", "n1");
  await pass(MINUTE);
  await s.wrote("n2", "two");
  openNotes.waits("home");
  await pass(2 * SECOND);
  expect(s.versions()).toEqual(["two"]);
});

it("goes once more at once when it was asked during a send that then failed", async () => {
  const s = source("home");
  await s.wrote("n1", "pack");
  let fail = () => {};
  jest
    .spyOn(s.conn.client, "call")
    .mockImplementationOnce(() => new Promise((_, no) => (fail = () => no(new TypeError("network")))) as never);
  await start(s);
  await s.feed("offline");
  await s.feed("live");
  expect(s.asked).toEqual([]);
  await act(async () => fail());
  await pass(0);
  expect(s.versions()).toEqual(["pack"]);
});

it("keeps its count of tries when the list of sources is made again", async () => {
  const s = source("home");
  await s.wrote("n1", "pack");
  s.server.state.down = true;
  const { rerender } = await start(s);
  await pass(5 * MINUTE);
  s.asked.length = 0;
  await rerender({ conns: { home: s.conn } });
  await pass(2 * MINUTE);
  expect(pauses(s.asked)).toEqual([30, 30, 30, 30]);
});

/** Numbers that look random and are the same in every run. */
function numbers(seed: number) {
  let n = seed;
  return (below: number) => {
    n = (Math.imul(n, 1664525) + 1013904223) >>> 0;
    return (n >>> 8) % below;
  };
}

/** For up to 400 seconds every save fails at the server or at a proxy in front of it, some with a time to come back. */
function failsForAWhile(s: Source, any: (below: number) => number) {
  const until = Date.now() + any(400) * SECOND;
  const status = [500, 502, 503][any(3)]!;
  const wait = any(2) ? any(90) : undefined;
  if (any(2)) s.says.proxy = { status: status === 500 ? 522 : status, retryAfter: wait, until };
  else {
    const fails = failing(status, undefined, wait);
    s.says.refuse = (c) => (Date.now() < until ? fails(c) : undefined);
  }
}

it("sends everything once, or keeps what needs the person, whatever happens in between", async () => {
  const sequences = 300;
  for (let seed = 1; seed <= sequences; seed++) {
    noteMocks.reset();
    heard.clear();
    (AppState as { currentState: string }).currentState = "active";
    const any = numbers(seed);
    const all = [source("home"), source("work")];
    const { rerender, unmount } = await start(...all);
    const wrote = new Map(all.map((s) => [s, [] as string[]]));
    const held = new Map(all.map((s) => [s, [] as string[]]));
    const open = new Set<string>();
    let front = true;
    for (let step = 0; step < 14; step++) {
      const s = all[any(2)]!;
      const { id } = s.conn.source;
      const mine = wrote.get(s)!;
      const what = any(12);
      if (what < 2) {
        const key = `n${seed}_${step}`;
        const choice = any(5) === 0;
        if (choice) {
          s.server.note(`old_${key}`, `kept ${key}`);
          s.server.oldDraft(`d_${key}`, `old_${key}`, "of an older app");
          held.get(s)!.push(key);
        }
        await s.wrote(key, key, choice ? { artifactId: `old_${key}` } : {});
        mine.push(key);
        // As its page says when it is left.
        openNotes.waits(id);
      } else if (what === 2) s.server.state.down = !s.server.state.down;
      else if (what === 3) s.server.state.loseAnswer = true;
      else if (what === 4) await s.feed(["offline", "connecting", "live", "polling"][any(4)]!);
      else if (what === 5) {
        front = !front;
        await app(front ? "active" : "background");
      } else if (what === 6 && mine.length) {
        const key = mine[any(mine.length)]!;
        const name = `${id}/${key}`;
        if (open.delete(name)) openNotes.remove(id, key, true);
        else {
          open.add(name);
          openNotes.add(id, key);
        }
      } else if (what === 7) {
        const until = Date.now() + any(100) * SECOND;
        s.says.refuse = (c) =>
          c.method === "POST" && Date.now() < until
            ? {
                status: 429,
                body: { error: { kind: "rate_limited", message: "wait", retry_after: Math.ceil((until - Date.now()) / SECOND) } },
              }
            : undefined;
      } else if (what === 11) failsForAWhile(s, any);
      else if (what === 8) await rerender({ conns: Object.fromEntries(all.map((a) => [a.conn.source.id, a.conn])) });
      await pass(any(3) ? any(40 * SECOND) : 0);
      if (!front) expect([seed, step, timers()]).toEqual([seed, step, 0]);
    }
    // Then everything answers again, and nobody presses anything.
    for (const s of all) s.server.state.down = false;
    for (const name of open) {
      const [place, key] = name.split("/");
      openNotes.remove(place!, key!, true);
    }
    if (!front) await app("active");
    // Errors can go on for 400 seconds yet, and the last of them is followed by a pause of five minutes.
    await pass(15 * MINUTE);
    for (const s of all) {
      const choices = held.get(s)!;
      const sent = wrote.get(s)!.filter((k) => !choices.includes(k));
      expect([seed, (await s.waiting()).sort()]).toEqual([seed, [...choices].sort()]);
      expect([seed, s.versions().sort()]).toEqual([seed, [...sent, ...choices.map((k) => `kept ${k}`)].sort()]);
    }
    expect([seed, timers()]).toEqual([seed, 0]);
    await unmount();
  }
}, 120_000);
