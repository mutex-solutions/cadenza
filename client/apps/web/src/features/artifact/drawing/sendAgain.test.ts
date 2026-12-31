// A save that got no answer goes out again by itself, once and only once, whatever got lost on the way.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { FileRef } from "@cadenza/app-transport/api";
import { makeServices } from "../../../app/test/helpers.tsx";
import { words } from "../../../app/unsentStore.ts";
import { withTabLocks } from "../test/tabLocks.ts";
import { settleKept } from "./putKept.ts";
import { Session } from "./session.ts";
import { hold, lock } from "./unsavedDrawings.ts";

vi.mock("./loadDrawing.ts", () => ({
  loadDrawing: async () => ({
    pictures: async () => ({ upload: async () => ({ box: [0, 0, 1, 1] }) }),
  }),
}));

type Loss = "request" | "answer" | "half" | undefined;

/** One drawing by the server's rules, and a line to it: lose says what gets lost of the next save. */
function drawingServer(versions: string[] = []) {
  const first = new Set<string>();
  const saves: string[] = [];
  let made = versions.length ? 1 : 0;
  const line = { lose: (): Loss => undefined };
  /** done: what the server does with a save that arrives. */
  const save = (id: string, done: () => { status?: number; body: unknown }) => {
    saves.push(id);
    const lost = line.lose();
    if (lost === "request") throw new TypeError("Failed to fetch");
    const out = done();
    if (lost === "answer") throw new TypeError("Failed to fetch");
    return lost === "half" ? new Response(JSON.stringify(out.body).slice(0, 9)) : Response.json(out.body, { status: out.status ?? 200 });
  };
  const answer = () => ({ body: { artifact_id: "t1", version: versions.length } });
  const stale = { status: 409, body: { error: { kind: "conflict", reason: "stale", message: "changed" } } };
  const fetch: typeof globalThis.fetch = async (input, init) => {
    const path = new URL(String(input), "http://x").pathname;
    const sent = JSON.parse(typeof init?.body === "string" ? init.body : "{}") as {
      file: FileRef;
      retry_id: string;
      save_id: string;
      base_version: number;
    };
    if (path.endsWith("/artifacts/drawings"))
      return save(sent.retry_id, () => {
        if (!first.has(sent.retry_id)) {
          first.add(sent.retry_id);
          made++;
          versions.push(sent.file.sha256);
        }
        return { body: { artifact_id: "t1", version: 1 } };
      });
    if (path.endsWith("/artifacts/t1/drawing"))
      return save(sent.save_id, () => {
        if (sent.file.sha256 === versions.at(-1)) return answer();
        if (sent.base_version !== versions.length) return stale;
        versions.push(sent.file.sha256);
        return answer();
      });
    if (path.endsWith("/threads/t1"))
      return Response.json({ posts: versions.map((_, i) => ({ id: `p${i}`, seq: i + 1, kind: "update" })), thread: { id: "t1" } });
    return Response.json({});
  };
  const { services } = makeServices({}, { fetch, baseUrl: "https://cadenza.example" });
  // A stored scene is named by its shapes.
  services.upload = async (files) =>
    Promise.all(
      files.map(async (f) => ({
        name: f.name,
        type: f.type,
        size: 1,
        sha256: (JSON.parse(await f.text()) as { elements: { id: string }[] }).elements.map((e) => e.id).join(),
      })),
    );
  return { services, versions, saves, line, drawings: () => made };
}
type Server = ReturnType<typeof drawingServer>;

const open = ({ services }: Server, start: Partial<Session["start"]> = {}) =>
  new Session(services, { title: "", resolve: async () => "", ...start }, () => {});
const draw = (s: Session, ...ids: string[]) => s.change({ elements: ids.map((id) => ({ id, type: "rectangle" })) as never, files: {} });
const drawMore = (s: Session, id: string) => draw(s, ...s.draft.scene.elements.map((e) => (e as { id: string }).id), id);
const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);

let onLine = true;
beforeEach(() => {
  localStorage.clear();
  onLine = true;
  vi.useFakeTimers();
  vi.spyOn(navigator, "onLine", "get").mockImplementation(() => onLine);
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe.each(["request", "answer", "half"] as const)("a save whose %s got lost", (lost) => {
  it.each([1, 2, 5])("goes out again by itself, and is one drawing: lost %i times", async (times) => {
    const server = drawingServer();
    let left = times;
    server.line.lose = () => (left-- > 0 ? lost : undefined);
    const s = open(server);
    draw(s, "a");
    expect(await s.save(true)).toBe(false);
    expect([s.offline, s.again]).toEqual([false, true]);
    await pass(2 * 60_000);
    expect([s.dirty, s.again, s.offline]).toEqual([false, false, false]);
    expect(server.versions).toEqual(["a"]);
    expect(server.drawings()).toBe(1);
    expect(server.saves).toHaveLength(times + 1);
    expect(new Set(server.saves).size, "the same save each time").toBe(1);
    expect(words.all("home", "drawing")).toEqual([]);
  });

  it("goes out while a stroke comes every second, before what was drawn since", async () => {
    const server = drawingServer(["old"]);
    const s = open(server, { id: "t1", version: 1 });
    draw(s, "old", "a");
    server.line.lose = () => lost;
    void s.save(true);
    for (let i = 0; i < 60; i++) {
      await pass(1000);
      drawMore(s, `s${i}`);
    }
    expect(server.saves).toHaveLength(6); // at 0, 2, 6, 14, 30 and 60 seconds
    server.line.lose = () => undefined;
    await pass(30_000);
    const all = ["old", "a", ...Array.from({ length: 60 }, (_, i) => `s${i}`)].join();
    expect(server.versions).toEqual(["old", "old,a", all]);
    expect(s.dirty).toBe(false);
  });
});

it("waits 2, 4, 8, 16, then 30 seconds, and starts small again only after something was sent", async () => {
  const server = drawingServer();
  let lost: Loss = "request";
  server.line.lose = () => lost;
  const at: number[] = [];
  const began = Date.now();
  const s = open(server);
  draw(s, "a");
  void s.save(true);
  let seen = 0;
  const watch = async (seconds: number) => {
    for (let i = 0; i < seconds; i++) {
      await pass(1000);
      if (server.saves.length > seen) at.push(Math.round((Date.now() - began) / 1000));
      seen = server.saves.length;
    }
  };
  await watch(125);
  expect(at).toEqual([1, 2, 6, 14, 30, 60, 90, 120]);
  lost = undefined;
  await watch(30);
  expect(s.dirty).toBe(false);
  lost = "answer";
  draw(s, "a", "b");
  void s.save(true);
  await pass(0);
  const sent = server.saves.length;
  await pass(2000);
  expect(server.saves).toHaveLength(sent + 1);
  s.stop();
});

it("sends nothing while the browser is offline, says so, and goes on once it is back", async () => {
  const server = drawingServer();
  const s = open(server);
  server.line.lose = () => "answer";
  draw(s, "a");
  await s.save(true);
  onLine = false;
  await pass(10 * 60_000);
  expect([s.offline, s.again]).toEqual([true, false]);
  expect(server.saves).toHaveLength(1);
  onLine = true;
  server.line.lose = () => undefined;
  expect(await s.save()).toBe(true);
  expect(server.versions).toEqual(["a"]);
  expect(server.saves).toHaveLength(2);
});

it("tries nothing again in a closed editor, in one another tab took over, or while a choice is open", async () => {
  for (const end of [
    (s: Session) => {
      s.stop();
      s.left = true;
    },
    (s: Session) => void (s.blocked = true),
    (s: Session) => void (s.resume = true),
  ]) {
    const server = drawingServer();
    server.line.lose = () => "answer";
    const s = open(server);
    draw(s, "a");
    await s.save(true);
    end(s);
    await pass(4 * 60_000);
    expect(server.saves).toHaveLength(1);
    localStorage.clear();
  }
});

it("asks once about somebody else's version that came meanwhile, and tries nothing again", async () => {
  const server = drawingServer(["old"]);
  server.line.lose = () => "request";
  const s = open(server, { id: "t1", version: 1 });
  draw(s, "old", "a");
  await s.save(true);
  server.versions.push("theirs");
  server.line.lose = () => undefined;
  await pass(5 * 60_000);
  expect(s.conflict?.version).toBe(2);
  expect([s.again, server.saves.length]).toEqual([false, 2]);
  expect(server.versions).toEqual(["old", "theirs"]);
  expect(words.read("home", "drawing", "t1")).toContain('"a"');
});

it.each([
  ["with tab locks: in the stored drawing's place", "t1", withTabLocks],
  ["without them: where it was", "new", (run: () => Promise<void>) => run()],
])("asks once more about a closed drawing's save, and leaves what was drawn since, %s", (_, place, locks) =>
  locks(async () => {
    const server = drawingServer();
    server.line.lose = () => "answer";
    const s = open(server, { title: "Map" });
    draw(s, "a");
    await s.save(true);
    draw(s, "a", "b");
    s.stop();
    s.left = true;
    expect(await settleKept(server.services, "new"), "still no answer").toMatchObject({ status: 0 });
    await pass(5 * 60_000);
    expect(server.saves, "nothing goes by itself").toHaveLength(2);
    server.line.lose = () => undefined;
    expect(await settleKept(server.services, "new")).toBe(false);
    expect(server.versions).toEqual(["a"]);
    expect(words.all("home", "drawing").map(([key]) => key)).toEqual([place]);
    expect(words.read("home", "drawing", place)).toContain('"b"');
    expect(words.read("home", "drawing", place)).not.toContain('"sent"');
  }),
);

it("lets an editor in this tab have a drawing at once that is being asked about, and never one another tab has open", () =>
  withTabLocks(async () => {
    const server = drawingServer();
    server.line.lose = () => "answer";
    const s = open(server);
    draw(s, "a");
    await s.save(true);
    s.stop();
    s.left = true;
    const enter = vi.fn();
    let answer = () => {};
    const { upload } = server.services;
    server.services.upload = async (...args) => {
      await new Promise<void>((go) => (answer = go));
      return upload(...args);
    };
    const asking = settleKept(server.services, "new");
    await pass(10);
    const close = lock(s.store.name, false, enter);
    await pass(10);
    expect(enter.mock.calls).toEqual([[true]]);
    server.line.lose = () => undefined;
    answer();
    await asking;
    expect(words.read("home", "drawing", "new"), "it is the editor's now").toContain('"sent"');
    const { length } = server.saves;
    expect(await settleKept(server.services, "new")).toBe(true);
    expect(server.saves, "an open drawing is its editor's to send").toHaveLength(length);
    close();
    server.services.upload = upload;
    await pass(10);
    expect(await settleKept(server.services, "new")).toBe(false);
    expect(server.versions).toEqual(["a"]);
  }));

/** The first save of a new drawing reached the server and its answer got lost, and the editor was closed. */
async function lostFirst(...later: string[]) {
  const server = drawingServer();
  server.line.lose = () => "answer";
  const s = open(server, { title: "Map" });
  draw(s, "a");
  await s.save(true);
  if (later.length) draw(s, "a", ...later);
  s.stop();
  s.left = true;
  return server;
}
const newest = (server: Server): Session["draft"]["scene"] => ({
  elements: server.versions
    .at(-1)!
    .split(",")
    .map((id) => ({ id })) as never,
  files: {},
});
/** The person opens the stored drawing from the library, as another editor does. */
async function openStored(server: Server) {
  const s = open(server, { id: "t1", version: server.versions.length });
  await s.open();
  if (!s.resume) s.draft.scene = newest(server);
  return s;
}
const keptShapes = (name: string) =>
  (JSON.parse(words.read("home", "drawing", name) ?? "null") as Session["draft"] | null)?.scene.elements.map(
    (e) => (e as { id: string }).id,
  );

it("leaves what was drawn on the stored drawing since, when the first save is answered at last", async () => {
  const server = await lostFirst();
  onLine = false;
  const stored = await openStored(server);
  drawMore(stored, "offline");
  expect(await stored.save(true)).toBe(false);
  stored.stop();
  stored.left = true;
  onLine = true;
  server.line.lose = () => undefined;
  expect(await settleKept(server.services, "new")).toBe(false);
  expect(keptShapes("t1")).toEqual(["a", "offline"]);
  expect(keptShapes("new"), "the server has all of it").toBeUndefined();
  const again = await openStored(server);
  expect(await again.save(true)).toBe(true);
  expect(server.versions).toEqual(["a", "a,offline"]);
  expect(server.drawings()).toBe(1);
});

it("keeps later strokes of the new drawing beside those on the stored one, and asks which to keep", async () => {
  const server = await lostFirst("later");
  onLine = false;
  const stored = await openStored(server);
  drawMore(stored, "offline");
  await stored.save(true);
  stored.stop();
  stored.left = true;
  onLine = true;
  server.line.lose = () => undefined;
  expect(await settleKept(server.services, "new")).toBe(false);
  expect(keptShapes("t1")).toEqual(["a", "offline"]);
  expect(keptShapes("new")).toEqual(["a", "later"]);
  const again = await openStored(server);
  expect(await again.save(true)).toBe(true);
  const first = open(server);
  await first.open();
  expect(await first.save(true)).toBe(false);
  expect(first.conflict?.version).toBe(2);
  expect(keptShapes("new")).toEqual(["a", "later"]);
  expect(server.versions).toEqual(["a", "a,offline"]);
  expect(server.drawings()).toBe(1);
});

it("keeps later strokes apart while the stored drawing is open, also before anything is drawn there", () =>
  withTabLocks(async () => {
    const server = await lostFirst("later");
    const stored = await openStored(server);
    const close = lock(stored.store.name, false, () => {});
    await pass(10);
    server.line.lose = () => undefined;
    expect(await settleKept(server.services, "new")).toBe(false);
    drawMore(stored, "here");
    stored.keep();
    expect(keptShapes("new")).toEqual(["a", "later"]);
    expect(keptShapes("t1")).toEqual(["a", "here"]);
    close();
  }));

it("keeps later strokes under the new drawing without tab locks: the stored one may be open with nothing drawn yet", async () => {
  const server = await lostFirst("later");
  const stored = await openStored(server);
  server.line.lose = () => undefined;
  expect(await settleKept(server.services, "new")).toBe(false);
  drawMore(stored, "here");
  stored.keep();
  expect(keptShapes("new")).toEqual(["a", "later"]);
  expect(keptShapes("t1")).toEqual(["a", "here"]);
  expect(server.versions).toEqual(["a"]);
});

it("keeps strokes of the new drawing that is still open, when another tab without tab locks has the stored one open", async () => {
  const server = drawingServer();
  server.line.lose = () => "answer";
  const first = open(server, { title: "Map" });
  draw(first, "a");
  await first.save(true);
  drawMore(first, "later");
  const stored = await openStored(server);
  server.line.lose = () => undefined;
  expect(await first.settle()).toBe(true);
  drawMore(first, "more");
  first.keep();
  drawMore(stored, "here");
  stored.keep();
  expect(keptShapes("copy/t1"), "a row of its own").toEqual(["a", "later", "more"]);
  expect(keptShapes("t1")).toEqual(["a", "here"]);
  expect(await first.save(true)).toBe(true);
  expect(server.versions).toEqual(["a", "a,later,more"]);
  expect(
    words.all("home", "drawing").map(([key]) => key),
    "its row is gone, the other drawing's strokes stay",
  ).toEqual(["t1"]);
  for (const s of [first, stored]) s.stop();
});

it.each([
  ["without tab locks", (run: () => Promise<void>) => run()],
  ["with them", withTabLocks],
])("leaves the next new drawing of another tab alone when a saved one is drawn on, %s", (_, locks) =>
  locks(async () => {
    const server = drawingServer();
    const first = open(server, { title: "Map" });
    draw(first, "a");
    expect(await first.save(true)).toBe(true);
    const next = open(drawingServer(), { title: "Plan" });
    await next.open();
    draw(next, "b");
    next.keep();
    drawMore(first, "later");
    first.keep();
    expect(keptShapes("new")).toEqual(["b"]);
    expect(words.all("home", "drawing")).toHaveLength(2);
    expect(await first.save(true)).toBe(true);
    expect(server.versions).toEqual(["a", "a,later"]);
    expect(words.all("home", "drawing").map(([key]) => key)).toEqual(["new"]);
    for (const s of [first, next]) s.stop();
  }),
);

/** Without tab locks: "a" is stored, and what was drawn since waits in a row of its own, as its page went away. */
async function laterApart(server: Server, ...later: string[]) {
  const first = open(server, { title: "Map" });
  draw(first, "a");
  await first.save(true);
  for (const id of later) drawMore(first, id);
  first.keep();
  return first;
}
const rows = () => words.all("home", "drawing").map(([key]) => key);

it("offers the later strokes of a new drawing on the stored one without tab locks, and saving them ends their row", async () => {
  const server = drawingServer();
  (await laterApart(server, "later")).blocked = true;
  const stored = await openStored(server);
  expect([stored.resume, stored.draft.version]).toEqual([true, 1]);
  stored.stop();
  expect(rows(), "nothing is chosen yet").toEqual(["copy/t1"]);
  expect(stored.loses()).toBe(false);
  expect(await stored.save(true)).toBe(true);
  expect(server.versions).toEqual(["a", "a,later"]);
  expect(rows()).toEqual([]);
  drawMore(stored, "more");
  stored.keep();
  expect(rows(), "from now on it is the stored drawing's").toEqual(["t1"]);
  expect((await openStored(server)).draft.scene.elements).toHaveLength(3);
});

it("ends the row of later strokes when they are discarded on the stored drawing", async () => {
  const server = drawingServer();
  (await laterApart(server, "later")).blocked = true;
  const stored = await openStored(server);
  stored.discard();
  expect(rows()).toEqual([]);
  expect((await openStored(server)).resume).toBe(false);
  expect(server.versions).toEqual(["a"]);
});

it("keeps the row of later strokes until they are stored, and asks about them once", async () => {
  const server = drawingServer();
  (await laterApart(server, "later")).blocked = true;
  const stored = await openStored(server);
  server.line.lose = () => "request";
  expect(await stored.save(true)).toBe(false);
  expect(rows().sort()).toEqual(["copy/t1", "t1"]);
  stored.stop();
  stored.blocked = true; // the page is gone
  server.line.lose = () => undefined;
  const again = await openStored(server);
  expect(await again.save(true)).toBe(true);
  expect(server.versions).toEqual(["a", "a,later"]);
  expect(rows()).toEqual([]);
});

it("asks about a save of offered strokes that got no answer until there is one, and then no more", async () => {
  const server = drawingServer();
  const first = await laterApart(server, "later");
  server.line.lose = () => "answer";
  expect(await first.save(true)).toBe(false);
  drawMore(first, "more");
  first.keep();
  first.blocked = true;
  const stored = await openStored(server);
  expect(await stored.save(true)).toBe(false);
  stored.stop();
  stored.blocked = true;
  server.line.lose = () => undefined;
  expect(rows().sort()).toEqual(["copy/t1", "t1"]);
  for (const name of rows()) await settleKept(server.services, name);
  for (const name of rows()) expect(words.read("home", "drawing", name)).not.toContain('"sent"');
  expect(server.versions, "more waits for the person").toEqual(["a", "a,later"]);
  expect(await (await openStored(server)).save(true)).toBe(true);
  expect(server.versions).toEqual(["a", "a,later", "a,later,more"]);
  expect(rows()).toEqual([]);
});

it("leaves the row to the new drawing's editor when more was drawn there since it was offered", async () => {
  const server = drawingServer();
  const first = await laterApart(server, "later");
  const stored = await openStored(server);
  drawMore(first, "more");
  first.keep();
  expect(await stored.save(true)).toBe(true);
  expect(keptShapes("copy/t1")).toEqual(["a", "later", "more"]);
  drawMore(stored, "here");
  stored.keep();
  expect(keptShapes("t1")).toEqual(["a", "later", "here"]);
  expect(await first.save(true), "a question, as the other one saved first").toBe(false);
  expect(first.conflict?.version).toBe(2);
  for (const s of [first, stored]) s.stop();
});

it("asks about the stored drawing's own strokes first and about the later ones at the next Edit", async () => {
  const server = drawingServer();
  const own = open(server, { id: "t1", version: 1 });
  const first = await laterApart(server, "later");
  own.draft.scene = newest(server);
  drawMore(own, "own");
  for (const s of [own, first]) {
    s.stop();
    s.blocked = true;
  }
  const one = await openStored(server);
  expect(keptShapes("t1")).toEqual(["a", "own"]);
  expect(await one.save(true)).toBe(true);
  expect(rows()).toEqual(["copy/t1"]);
  const two = await openStored(server);
  expect(two.resume).toBe(true);
  expect(await two.save(true)).toBe(false);
  expect(two.conflict?.version).toBe(2);
  expect(rows(), "still there until something is chosen").toContain("copy/t1");
  two.discard();
  expect(rows()).toEqual([]);
  expect(server.versions).toEqual(["a", "a,own"]);
});

it("brings nothing back when the library's own try is answered after the person saved it all, without tab locks", async () => {
  const server = await lostFirst("later");
  server.line.lose = () => undefined;
  const { call } = server.services.client;
  let answer = () => {};
  const waits = new Promise<void>((go) => (answer = go));
  server.services.client.call = (async (...args: Parameters<typeof call>) => {
    const out = await call(...args);
    await waits;
    return out;
  }) as typeof call;
  const asking = settleKept(server.services, "new");
  await pass(10);
  server.services.client.call = call;
  const editor = open(server, { kept: "new" });
  await editor.open();
  expect(await editor.save(true)).toBe(true);
  expect(server.versions).toEqual(["a", "a,later"]);
  expect(rows()).toEqual([]);
  answer();
  await asking;
  expect(rows()).toEqual([]);
});

it("offers what a closed new drawing left where new ones are kept, and never another new drawing", async () => {
  const server = await lostFirst("later");
  server.line.lose = () => undefined;
  await settleKept(server.services, "new");
  expect(rows()).toEqual(["new"]);
  const stored = await openStored(server);
  expect(await stored.save(true)).toBe(true);
  expect(server.versions).toEqual(["a", "a,later"]);
  expect(rows()).toEqual([]);
  const next = open(drawingServer(), { title: "Plan" });
  draw(next, "b");
  next.stop();
  expect((await openStored(server)).resume).toBe(false);
  expect(rows()).toEqual(["new"]);
});

it("offers only what is in the stored drawing's own place with tab locks", () =>
  withTabLocks(async () => {
    const server = await lostFirst("later");
    onLine = false;
    await drawOffline(server, "here");
    onLine = true;
    server.line.lose = () => undefined;
    await settleKept(server.services, "new");
    const stored = await openStored(server);
    await stored.save(true);
    expect(rows()).toEqual(["new"]);
    expect((await openStored(server)).resume).toBe(false);
  }));

it("keeps later strokes once when two tabs without tab locks ask at the same time", async () => {
  const server = await lostFirst("later");
  server.line.lose = () => undefined;
  const tabs = [open(server, { kept: "new" }), open(server, { kept: "new" })];
  for (const s of tabs) {
    s.left = true;
    await s.open();
  }
  expect(await Promise.all(tabs.map((s) => s.settle()))).toEqual([true, true]);
  expect(words.all("home", "drawing").map(([key]) => key)).toEqual(["new"]);
  const s = open(server, { kept: "new" });
  await s.open();
  expect(await s.save(true)).toBe(true);
  expect(server.versions).toEqual(["a", "a,later"]);
  expect(words.all("home", "drawing")).toEqual([]);
});

it("gives the stored drawing's place back when what is kept there can't be read", () =>
  withTabLocks(async () => {
    const server = await lostFirst("later");
    words.keep("home", "drawing", "t1", "{");
    server.line.lose = () => undefined;
    await settleKept(server.services, "new");
    await pass(10);
    expect(await hold(words.nameOf("home", "drawing", "t1"))).toBeTypeOf("function");
    expect(keptShapes("new")).toEqual(["a", "later"]);
  }));

/** A repeatable run: the same number gives the same steps. */
const dice = (seed: number) => () => {
  seed = (seed + 0x6d2b79f5) | 0;
  let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
  return ((t ^ (t >>> 14)) >>> 0) / 2 ** 32;
};

/** Opens the stored drawing, draws on it without a connection, and presses Done. answered: what gets its answer before the stroke. */
async function drawOffline(server: Server, stroke: string, answered?: () => Promise<unknown>) {
  const wasOnLine = onLine;
  onLine = false;
  const stored = await openStored(server);
  const close = lock(stored.store.name, false, () => {});
  void stored.save(true);
  if (answered) {
    const { lose } = server.line;
    onLine = true;
    server.line.lose = () => undefined;
    await answered();
    server.line.lose = lose;
    onLine = false;
  }
  drawMore(stored, stroke);
  stored.stop();
  stored.left = true;
  close();
  onLine = wasOnLine;
}

/** Two drawings went on from the same one: each stroke is on the server, or is kept for the person's choice. */
function nothingGone(server: Server, strokes: number, said: string) {
  const names = words.all("home", "drawing").map(([name]) => name);
  const there = new Set([...server.versions.flatMap((v) => v.split(",")), ...names.flatMap((name) => keptShapes(name) ?? [])]);
  const gone = Array.from({ length: strokes }, (_, i) => `s${i}`).filter((id) => !there.has(id));
  expect(gone, `${said}: strokes gone`).toEqual([]);
  expect(new Set(server.versions).size, `${said}: no version twice`).toBe(server.versions.length);
}

/** Each version is the one before with more strokes, and the last has them all. */
function oneLine({ versions }: Server, all: string, said: string) {
  expect(versions.at(-1), said).toBe(all);
  expect(new Set(versions).size, `${said}: no version twice`).toBe(versions.length);
  versions.forEach((v, i) => expect(all.startsWith(v) && v.length > (versions[i - 1] ?? "").length, said).toBe(true));
}

const RUNS = 200;
const LOSSES = ["request", "answer", "half", undefined, undefined] as const;

/** The row a new drawing waits in, if there is one. */
const rowOf = () => ["new", "copy/t1"].find((name) => words.read("home", "drawing", name) !== null);

/** The person comes back: to the row, and saves what waits there, or to the stored drawing, which offers it too without tab locks. */
async function openAgain(server: Server, version: number, ask: boolean) {
  // The library asks once more about each save without an answer, before anybody opens the drawing.
  if (ask) for (const [name] of words.all("home", "drawing")) await settleKept(server.services, name);
  const row = rowOf();
  const onStored = !navigator.locks && !!row && !!words.read("home", "drawing", row)?.includes('"id":"t1"');
  // Its own strokes are offered first. With none there, a row is pressed as often as Edit: the drawing may not be listed.
  const edit = !row || (onStored && (version % 2 === 1 || words.read("home", "drawing", "t1") !== null));
  const s = open(server, server.versions.length && edit ? { id: "t1", version } : { kept: row });
  await s.open();
  if (s.resume) void s.save(true);
  else if (server.versions.length) {
    s.draft.version = server.versions.length;
    s.draft.scene = newest(server);
  }
  return s;
}

async function randomRuns() {
  let apart = 0;
  let bothOpen = 0;
  for (let seed = 1; seed <= RUNS; seed++) {
    localStorage.clear();
    onLine = true;
    const roll = dice(seed);
    const isNew = roll() < 0.5;
    const server = drawingServer(isNew ? [] : ["old"]);
    let bad = true;
    server.line.lose = () => (bad ? LOSSES[Math.floor(roll() * LOSSES.length)] : undefined);
    let s = open(server, isNew ? {} : { id: "t1", version: 1 });
    if (!isNew) s.draft.scene = { elements: [{ id: "old" }] as never, files: {} };
    let strokes = 0;
    const did: string[] = [];
    let besides = false;
    for (let i = 0; i < 25; i++) {
      const r = roll();
      const unheard = server.versions.length > 0 && !!words.read("home", "drawing", "new")?.includes('"sent"');
      if (r < 0.45) {
        did.push("stroke");
        drawMore(s, `s${strokes++}`);
      } else if (r < 0.6) {
        did.push("save");
        void s.save(true);
      } else if (r < 0.7) {
        did.push("network");
        onLine = !onLine;
        if (onLine) void s.save();
      } else if (r > 0.97 && isNew && server.versions.length && s.store.name !== words.nameOf("home", "drawing", "t1")) {
        // Another tab has the stored drawing open while this one still has the new one.
        did.push("both");
        besides = true;
        bothOpen++;
        await drawOffline(server, `s${strokes++}`, () => s.save(true));
      } else if (r < 0.8 || (r > 0.9 && unheard)) {
        const { version } = s.draft;
        s.keep();
        s.blocked = true; // the page is gone: nothing of it is stored or sent
        if (r < 0.8) did.push("reload");
        else {
          did.push("stored");
          besides = true;
          await drawOffline(server, `s${strokes++}`, roll() < 0.5 ? () => settleKept(server.services, "new") : undefined);
        }
        const ask = roll() < 0.5;
        if (ask) did.push("ask");
        s = await openAgain(server, version, ask);
      } else {
        did.push("wait");
        await pass(Math.floor(roll() * 40_000));
      }
      await pass(Math.floor(roll() * 1500));
    }
    bad = false;
    if (!onLine) {
      onLine = true;
      void s.save();
    }
    await pass(60_000);
    const said = `run ${seed}: ${did.join()}`;
    expect([s.draft.sent, s.again], `${said}: nothing without an answer is left`).toEqual([undefined, false]);
    if (s.dirty) await s.save(true);
    if (!besides) expect(s.dirty, said).toBe(false);
    if (!strokes) continue;
    expect(server.drawings(), said).toBe(1);
    if (besides) {
      apart++;
      s.stop();
      nothingGone(server, strokes, said);
      continue;
    }
    oneLine(server, [...(isNew ? [] : ["old"]), ...Array.from({ length: strokes }, (_, i) => `s${i}`)].join(), said);
    s.stop();
  }
  expect(apart, "runs that drew on the stored drawing too").toBeGreaterThan(RUNS / 20);
  expect(bothOpen, "times both were open").toBeGreaterThan(RUNS / 20);
}

it(`makes one drawing and loses no stroke in ${RUNS} random runs without tab locks`, randomRuns, 60_000);
it(`makes one drawing and loses no stroke in ${RUNS} random runs with tab locks`, () => withTabLocks(randomRuns), 60_000);
