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
  const says = { refuse: undefined as ((c: Call) => { status: number; body: unknown } | undefined) | undefined };
  const server = noteServer((call) => says.refuse?.(call));
  const asked: number[] = [];
  let connection = "live";
  const listeners = new Set<() => void>();
  const client = createClient({
    fetch: (...args) => {
      asked.push(Date.now());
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

/** Numbers that look random and are the same in every run. */
function numbers(seed: number) {
  let n = seed;
  return (below: number) => {
    n = (Math.imul(n, 1664525) + 1013904223) >>> 0;
    return (n >>> 8) % below;
  };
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
      const what = any(11);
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
      } else if (what === 8) await rerender({ conns: Object.fromEntries(all.map((a) => [a.conn.source.id, a.conn])) });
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
    await pass(10 * MINUTE);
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
