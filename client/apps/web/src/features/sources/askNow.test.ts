import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { LibraryStore } from "@cadenza/app-state/web";
import { ApiError, memoryStorage, SyncEngine, type Client } from "@cadenza/app-transport";
import { askNow } from "./askNow.ts";
import { SourceRegistry } from "./registry.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);
const lost = () => new ApiError("offline", "no answer", 0);

/** A source that was just asked for its changes and is asked again every 5 s. Each answer takes `takes` ms. */
async function source(library: { error?: unknown } = {}) {
  const at = { takes: 1, away: false };
  const events = vi.fn(async () => {
    const { away, takes } = at;
    await new Promise((done) => setTimeout(done, takes));
    if (away) throw lost();
    return { events: [], last: 1 };
  });
  const changes = askNow({ call: events } as unknown as Client, Date.now);
  const sync = new SyncEngine({ client: changes.client, storage: memoryStorage(), eventSource: null, libraryOnly: true });
  const reload = vi.fn(async () => undefined);
  const store = { getState: () => library, reload } as unknown as LibraryStore;
  await sync.start();
  await pass(1);
  events.mockClear();
  return { at, events, sync, reload, ask: () => changes.ask({ sync, library: store }) };
}

it("asks once when the ordinary question is due in the same moment, whichever comes first", async () => {
  const early = await source();
  await pass(4_999);
  early.ask();
  await pass(100);
  expect(early.events).toHaveBeenCalledTimes(1);
  early.sync.stop();

  const late = await source();
  late.at.takes = 50;
  await pass(5_000);
  expect(late.events).toHaveBeenCalledTimes(1);
  late.ask();
  await pass(100);
  expect(late.events).toHaveBeenCalledTimes(1);
  expect(late.sync.getState().connection).toBe("polling");
  late.sync.stop();
});

it("asks the next ordinary question 5 s after it", async () => {
  const { events, sync, ask } = await source();
  await pass(3_000);
  ask();
  await pass(4_900);
  expect(events).toHaveBeenCalledTimes(1);
  await pass(200);
  expect(events).toHaveBeenCalledTimes(2);
  sync.stop();
});

it("does not wait for a question that was sent before", async () => {
  const { at, events, sync, ask } = await source();
  at.takes = 20_000;
  await pass(5_500);
  Object.assign(at, { takes: 1, away: true });
  ask();
  await pass(10);
  expect(events).toHaveBeenCalledTimes(2);
  expect(sync.getState().connection).toBe("offline");
  sync.stop();
});

it("asks again when the question of the same moment was lost on its way", async () => {
  const { at, events, sync, ask } = await source();
  Object.assign(at, { takes: 5, away: true });
  await pass(5_000);
  at.away = false;
  ask();
  await pass(20);
  expect(events).toHaveBeenCalledTimes(2);
  expect(sync.getState().connection).toBe("polling");
  sync.stop();
});

it("asks a server that answers only for the rows that did not come", async () => {
  const { events, sync, reload, ask } = await source({ error: lost() });
  ask();
  await pass(10);
  expect([reload.mock.calls.length, events.mock.calls.length]).toEqual([1, 0]);
  sync.stop();
});

it("asks a server in the list once when its ordinary question is on its way", async () => {
  let asked = 0;
  const answers: typeof fetch = async (input) => {
    const { pathname } = new URL(String(input));
    if (pathname.endsWith("/token")) return Response.json({ access_token: "a", refresh_token: "r", expires: 9e12 });
    if (!pathname.endsWith("/events")) return Response.json({ items: [] });
    asked++;
    await new Promise((done) => setTimeout(done, 50));
    return Response.json({ events: [], last: 1 });
  };
  const r = start(answers);
  await pass(1_000);
  const first = asked;
  expect(first).toBeGreaterThan(0);
  while (asked === first) await pass(10);
  r.askNow();
  await pass(1_000);
  expect(asked - first).toBe(1);
  r.stop();
});

function start(answers: typeof fetch) {
  const kept = new Map<string, string>();
  const shelf = {
    getItem: (k: string) => kept.get(k) ?? null,
    setItem: (k: string, v: string) => void kept.set(k, v),
    removeItem: (k: string) => void kept.delete(k),
  };
  const r = new SourceRegistry({ shelf, fetch: answers, assign: () => undefined, origin: "https://home.example", pollMs: 5_000 });
  r.setEnabled(true);
  r.add("https://a.example");
  kept.set("cadenza.source-token.a.example", "r");
  r.start();
  return r;
}

it.each(["online", "stop", "reconnect", "poll", "resync", "change"])("keeps the library wait through %s", async (path) => {
  const stopped = path === "stop";
  const offline = path === "reconnect" || path === "poll";
  let polls = 0;
  let asked = 0;
  const r = start(async (input) => {
    const { pathname } = new URL(String(input));
    if (pathname.endsWith("/token")) return Response.json({ access_token: "a", refresh_token: "r", expires: 9e12 });
    if (pathname.endsWith("/events")) {
      polls++;
      if (offline && polls === 2) throw new TypeError("offline");
      if (path === "change" && polls === 2) return Response.json({ events: [{ seq: 2, kind: "thread.changed" }], last: 2 });
      return Response.json({ events: [], last: path === "resync" || path === "change" ? 1 : 0 });
    }
    if (pathname.endsWith("/library") && ++asked === 1)
      return Response.json({ error: { kind: "rate_limited", message: "wait", retry_after: 30 } }, { status: 429 });
    return Response.json({ items: [] });
  });
  await pass(6_000);
  const scope = r.scope("a.example");
  if (offline) expect(scope?.sync.getState().connection).toBe("offline");
  if (path === "reconnect") r.askNow();
  await pass(1_000);
  expect(scope?.sync.getState().connection).toBe(path === "poll" ? "offline" : "polling");
  expect(asked).toBe(1);
  await pass(3_000);
  expect(scope?.library.getState().error?.retryAfter).toBe(30);
  if (path === "online" || stopped) r.askNow();
  await pass(10_000);
  if (path === "online" || stopped) r.askNow();
  expect(scope?.sync.getState().connection).toBe("polling");
  await pass(9_999);
  expect(asked).toBe(1);
  if (path === "change") scope?.library.changed();
  if (stopped) r.stop();
  await pass(2);
  if (!stopped) expect(scope?.library.getState().error).toBeUndefined();
  await pass(500);
  expect(asked).toBe(stopped ? 1 : 2);
  r.stop();
});
