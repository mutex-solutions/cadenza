/** The services' wiring between the change feed and the library. */
import { memoryStorage } from "@cadenza/app-transport";
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { libItem, libPage, makeServices } from "./test/helpers.tsx";
import { Stream } from "./test/stream.ts";

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => vi.useRealTimers());

describe("something shared with you", () => {
  it("says so when a copy arrives, and not on other changes", async () => {
    const stream = new Stream();
    const from = { id: "o_mai", handle: "mai", name: "Mai" };
    const { services } = makeServices(
      {
        "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
        "GET /api/v1/shared": () => ({
          body: { items: [{ id: "c1", from, state: "accepted", kind: "post", title: "Plan", link: "https://c.test/s/plan1234" }] },
        }),
      },
      { eventSource: () => stream as unknown as EventSource, pollMs: 1000 },
    );
    await services.sync.start();
    stream.emit("change", { seq: 2, kind: "share.decided", ref: "c1", at: Date.now() });
    await vi.advanceTimersByTimeAsync(1000);
    expect(services.toaster.getState()).toBeNull();
    stream.emit("change", { seq: 3, kind: "copy.shared", ref: "c1", at: Date.now() });
    await vi.waitFor(() => expect(services.toaster.getState()?.text).toBe("Mai shared “Plan” with you"));
    services.sync.stop();
    services.library.stop();
  });
});

describe("a note written in this browser", () => {
  it("is in the list when the server keeps it by itself, and one written elsewhere waits", async () => {
    const stream = new Stream();
    let items = [libItem("t1")];
    const { services } = makeServices(
      {
        "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
        "GET /api/v1/library": () => libPage(items),
        "POST /api/v1/drafts": () => ({ body: { id: "d1", revision: 1 } }),
      },
      { eventSource: () => stream as unknown as EventSource, pollMs: 1000 },
    );
    const { library } = services;
    await services.sync.start();
    await library.reload();
    await services.client.call("draft-save", { body: { title: "Note", body: "", files: [], revision: 0 } });
    items = [libItem("theirs", { updated_at: Date.now() }), libItem("note", { updated_at: Date.now() }), ...items];
    stream.emit("change", { seq: 2, kind: "draft.changed", ref: "d1", thread: "note", at: Date.now() });
    await vi.waitFor(() => expect(library.getState().items.map((i) => i.id)).toContain("note"));
    expect(library.getState().view.waiting.map((i) => i.id)).toEqual(["theirs"]);
    services.sync.stop();
    library.stop();
  });
});

describe("a note whose first version comes after the page was loaded again", () => {
  it("is in the list, and what somebody else added at that moment waits", async () => {
    const stream = new Stream();
    let items = [libItem("t1")];
    const load = () =>
      makeServices(
        {
          "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
          "GET /api/v1/library": () => libPage(items),
          "POST /api/v1/drafts": () => ({ body: { id: "d1", revision: 1 } }),
        },
        { eventSource: () => stream as unknown as EventSource, pollMs: 1000 },
      ).services;
    const before = load();
    await before.client.call("draft-save", { body: { title: "Note", body: "", files: [], revision: 0 } });
    before.library.stop();

    const { library, sync } = load();
    await sync.start();
    await library.reload();
    items = [libItem("theirs", { updated_at: Date.now() }), libItem("note", { updated_at: Date.now() }), ...items];
    stream.emit("change", { seq: 2, kind: "draft.changed", ref: "d1", thread: "note", at: Date.now() });
    await vi.waitFor(() => expect(library.getState().items.map((i) => i.id)).toContain("note"));
    expect(library.getState().view.waiting.map((i) => i.id)).toEqual(["theirs"]);
    sync.stop();
    library.stop();
  });
});

describe("the library after the server restarts", () => {
  it.each([
    { random: 0, delay: 2001 },
    { random: 1 - Number.EPSILON, delay: 2400 },
  ])("lists what was made while the server was away, without a reload, after $delay ms", async ({ random, delay }) => {
    const spread = vi.spyOn(Math, "random").mockReturnValue(random);
    onTestFinished(() => spread.mockRestore());
    let down = false;
    let items = [libItem("t1")];
    const up =
      <T>(reply: () => T) =>
      () => {
        if (down) throw new TypeError("connection refused");
        return reply();
      };
    const stream = new Stream();
    const { services } = makeServices(
      {
        "GET /api/v1/threads": up(() => ({ body: { threads: [] } })),
        "GET /api/v1/events": up(() => ({ body: { events: [], last: 185 } })),
        "GET /api/v1/library": up(() => libPage(items, { needs_you: items.length })),
      },
      { eventSource: () => stream as unknown as EventSource, pollMs: 1000 },
    );
    await services.sync.start();
    await services.library.reload();
    stream.emit("ready");
    await vi.advanceTimersByTimeAsync(200);
    expect(services.sync.getState().connection).toBe("live");
    expect(services.library.getState().items.map((i) => i.id)).toEqual(["t1"]);

    // The server stops: the stream gives up and the first poll fails.
    down = true;
    for (let i = 0; i < 3; i++) stream.onerror?.();
    await vi.advanceTimersByTimeAsync(0);
    expect(services.sync.getState().connection).toBe("offline");

    // The next poll waits 2 s plus up to 20% to spread retries across sources.
    down = false;
    items = [libItem("t2"), libItem("t1")];
    await vi.advanceTimersByTimeAsync(delay - 1);
    expect(services.sync.getState().connection).toBe("offline");
    await vi.advanceTimersByTimeAsync(1);
    expect(services.sync.getState().connection).toBe("polling");
    expect(services.library.getState().counts?.needs_you).toBe(1);
    await vi.advanceTimersByTimeAsync(150); // The library debounces its reload.
    // It waits behind the New button; the counts are up to date at once.
    expect(services.library.getState().view.waiting.map((i) => i.id)).toEqual(["t2"]);
    expect(services.library.getState().items.map((i) => i.id)).toEqual(["t1"]);
    expect(services.library.getState().counts?.needs_you).toBe(2);
    services.sync.stop();
    services.library.stop();
  });

  it("loads by itself when the server was away only for the first moment", async () => {
    let down = true;
    const up = (body: unknown) => () => {
      if (down) throw new TypeError("connection refused");
      return { body };
    };
    const stream = new Stream();
    const { services } = makeServices(
      { "GET /api/v1/threads": up({ threads: [] }), "GET /api/v1/library": up(libPage([libItem("t1")]).body) },
      { eventSource: () => stream as unknown as EventSource, pollMs: 1000 },
    );
    await services.sync.start();
    await services.library.reload();
    expect(services.library.getState().error?.offline).toBe(true);
    stream.onerror?.();
    down = false;
    // The browser asks again by itself.
    stream.emit("open");
    stream.emit("ready");
    await vi.advanceTimersByTimeAsync(1000);
    expect(services.library.getState().items.map((i) => i.id)).toEqual(["t1"]);
    services.sync.stop();
    services.library.stop();
  });
});

describe("the library when this device opens", () => {
  it("lists what was posted after its first read and before the live stream opened, without a reload", async () => {
    let items: ReturnType<typeof libItem>[] = [];
    const stream = new Stream();
    const { services } = makeServices(
      {
        "GET /api/v1/threads": () => ({ body: { threads: [] } }),
        "GET /api/v1/library": () => libPage(items, { needs_you: items.length }),
      },
      { eventSource: () => stream as unknown as EventSource },
    );
    // The page reads the library, and the stream is asked for but not open yet.
    await services.sync.start();
    await services.library.reload();
    expect(services.library.getState().items).toEqual([]);

    // Two agents post now: the stream was not open, so no change is sent for them.
    items = [libItem("t2"), libItem("t1")];
    stream.emit("ready");
    await vi.advanceTimersByTimeAsync(400);
    expect(services.library.getState().items.map((i) => i.id)).toEqual(["t2", "t1"]);
    services.sync.stop();
    services.library.stop();
  });

  it("tells the screens that follow changes, with no change named", async () => {
    const stream = new Stream();
    const { services } = makeServices(
      { "GET /api/v1/threads": () => ({ body: { threads: [] } }) },
      { eventSource: () => stream as unknown as EventSource },
    );
    const told: (string | undefined)[] = [];
    services.onChange((e) => told.push(e?.kind));
    await services.sync.start();
    stream.emit("ready");
    await vi.advanceTimersByTimeAsync(200);
    expect(told).toEqual([undefined]);
    services.sync.stop();
  });
});

it("notifies device listeners without reloading the library or inbox", async () => {
  const stream = new Stream();
  const { services, f } = makeServices(
    {
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    },
    { eventSource: () => stream as unknown as EventSource },
  );
  const seen: string[] = [];
  services.onChange((e) => e && seen.push(e.kind));
  await services.sync.start();
  await services.library.reload();
  stream.emit("ready");
  await vi.advanceTimersByTimeAsync(500);
  f.calls.length = 0;
  seen.length = 0;
  stream.emit("change", { seq: 1, kind: "device.signed_in", at: 1 });
  stream.emit("change", { seq: 2, kind: "device.changed", at: 2 });
  await vi.advanceTimersByTimeAsync(500);
  services.sync.stop();
  services.library.stop();
  expect(seen).toEqual(["device.signed_in", "device.changed"]);
  expect(services.sync.getState().cursor).toBe(2);
  expect(f.calls.map((c) => c.url)).toEqual([]);
});

it("takes the new mark off what you read on another device, without a request; a later version keeps it", async () => {
  const stream = new Stream();
  const rows = [libItem("t_a", { updated_at: 10, unread: true }), libItem("t_b", { updated_at: 30, unread: true })];
  const { services, f } = makeServices(
    { "GET /api/v1/library": () => libPage(rows), "GET /api/v1/threads": () => ({ body: { threads: [] } }) },
    { eventSource: () => stream as unknown as EventSource },
  );
  const seen: string[] = [];
  services.onChange((e) => e && seen.push(e.kind));
  await services.sync.start();
  await services.library.reload();
  stream.emit("ready");
  await vi.advanceTimersByTimeAsync(500);
  f.calls.length = 0;
  seen.length = 0;
  stream.emit("change", { seq: 1, kind: "device.changed", ref: "t_a", at: 20 });
  stream.emit("change", { seq: 2, kind: "device.changed", ref: "t_b", at: 20 });
  await vi.advanceTimersByTimeAsync(500);
  const unread = services.library.getState().items.map((i) => [i.id, !!i.unread]);
  services.sync.stop();
  services.library.stop();
  expect(unread).toEqual([
    ["t_a", false],
    ["t_b", true],
  ]);
  expect(seen).toEqual([]);
  expect(f.calls.map((c) => c.url)).toEqual([]);
});

it("follows changes from the sign-in check even while the connection code is loading", async () => {
  const stream = new Stream();
  const eventSource = vi.fn((_url: string) => stream as unknown as EventSource);
  const { services } = makeServices(
    {},
    {
      eventSource,
      fetch: async () => new Response("{}", { headers: { "Cadenza-After": "42" } }),
    },
  );
  await services.client.call("me");
  const changed = vi.fn();
  const stop = services.sync.subscribe(changed);
  await services.sync.start();
  expect(eventSource).toHaveBeenCalledWith(expect.stringContaining("after=42"));
  expect(changed).toHaveBeenCalledWith(expect.objectContaining({ cursor: 42 }));
  stop();
  services.sync.stop();
});

it("signing out before live updates load clears the copy and cancels pending work", async () => {
  const storage = memoryStorage({ "sync:v1": { v: 1 } });
  const eventSource = vi.fn(() => new Stream() as unknown as EventSource);
  const { services, f } = makeServices({}, { storage, eventSource });
  const starting = services.sync.start();
  const opening = services.sync.openThread("old");
  const cancelled = expect(opening).rejects.toMatchObject({ name: "AbortError" });
  await services.sync.clear();
  expect(storage.dump()).not.toHaveProperty("sync:v1");
  await Promise.all([starting, cancelled]);
  expect(eventSource).not.toHaveBeenCalled();
  expect(f.calls).toEqual([]);
});
