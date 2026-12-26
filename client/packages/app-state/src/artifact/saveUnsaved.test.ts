// Canvas text whose editor is closed, or closed with the app, on a server that comes and goes.
import { createClient, type SyncState } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { DraftHold } from "./drafts.ts";
import { saveUnsaved, unsavedWords } from "./saveUnsaved.ts";
import { UnsavedDrafts, type DraftShelf } from "./unsavedDrafts.ts";

interface Sent {
  id?: string;
  new_id?: string;
  title: string;
  body: string;
  revision?: number;
}

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const settle = () => vi.advanceTimersByTimeAsync(0);
const refused = (status: number, kind: string) => ({ status, body: { error: { kind, message: kind } } });

const FULL = "this account has reached its limit of 4 artifacts";

function world() {
  const server = {
    up: true,
    refuses: false,
    full: false,
    loseAnswers: false,
    drafts: new Map<string, Sent & { revision: number }>(),
    posts: 0,
  };
  const f = fakeFetch({
    "GET /api/v1/drafts": () => ({ body: { drafts: [...server.drafts].map(([id]) => ({ id })), revisions: true } }),
    "POST /api/v1/drafts": (c) => {
      server.posts++;
      if (!server.up) return refused(503, "unavailable");
      if (server.full) return { status: 403, body: { error: { kind: "forbidden", message: FULL } } };
      if (server.refuses) return refused(400, "invalid");
      const b = c.body as Sent;
      const id = b.id ?? b.new_id!;
      const was = server.drafts.get(id);
      if (b.id && !was) return refused(404, "not_found");
      if (was && was.revision !== b.revision) return refused(409, "conflict");
      const revision = (was?.revision ?? 0) + 1;
      server.drafts.set(id, { ...b, revision });
      return server.loseAnswers ? refused(504, "timeout") : { body: { id, updated_at: 1, revision } };
    },
  });
  // Draft ids are made up by the editor: any path under /drafts/ is one of them.
  const fetchDraft: typeof fetch = async (input, init) => {
    const id = /\/api\/v1\/drafts\/(d_\w+)$/.exec(String(input))?.[1];
    if (!id) return f.fetch(input, init);
    const d = server.drafts.get(id);
    const body = d ? { ...d, id, files: [] } : { error: { kind: "not_found", message: "gone" } };
    return new Response(JSON.stringify(body), { status: d ? 200 : 404, headers: { "Content-Type": "application/json" } });
  };
  const client = createClient({ fetch: fetchDraft });
  const texts = new Map<string, string>();
  const shelf: DraftShelf = {
    all: (source) => [...texts].filter(([k]) => k.startsWith(`${source}/`)).map(([k, v]) => [k.slice(source.length + 1), v]),
    put: (source, slot, text) => !!texts.set(`${source}/${slot}`, text),
    remove: (source, slot) => void texts.delete(`${source}/${slot}`),
  };
  const listeners = new Set<() => void>();
  let connection: SyncState["connection"] = "polling";
  const say = vi.fn();
  /** The app as it starts. */
  const start = () => {
    const drafts = new UnsavedDrafts(shelf);
    const stop = saveUnsaved({
      drafts,
      source: "home",
      client,
      connection: { getState: () => ({ connection }), subscribe: (l) => (listeners.add(l), () => void listeners.delete(l)) },
      say,
      onSaved: () => undefined,
    });
    return { drafts, stop };
  };
  const connect = (to: SyncState["connection"]) => {
    connection = to;
    for (const l of listeners) l();
  };
  /** Types and closes the app before anything was saved; hold is what the editor knew. */
  const typed = async (body: string, hold = new DraftHold(client), title = "Plan", slot = "s1", key = "new") => {
    const before = new UnsavedDrafts(shelf);
    before.shelve(before.owner("home"), slot, key, { content: { title, body, files: [] }, hold });
  };
  return { server, client, texts, start, connect, typed, say, bodies: () => [...server.drafts.values()].map((d) => d.body) };
}

it("saves what was typed before the app closed, once, and says so", async () => {
  const w = world();
  await w.typed("last words");
  w.start();
  await settle();
  expect(w.bodies()).toEqual(["last words"]);
  expect(w.texts.size).toBe(0);
  expect(w.say).toHaveBeenCalledWith("“Plan” is saved now.");
  w.start();
  await settle();
  expect(w.server.posts).toBe(1);
});

it("tries again when the connection is back, and after a pause when the server fails by itself", async () => {
  const w = world();
  w.server.up = false;
  await w.typed("last words");
  w.connect("offline");
  w.start();
  await settle();
  expect(w.server.posts).toBe(1);
  w.connect("polling");
  await settle();
  expect(w.server.posts).toBe(2);
  w.server.up = true;
  await vi.advanceTimersByTimeAsync(10_000);
  expect(w.bodies()).toEqual(["last words"]);
});

it("does not try when nothing waits, or after it was stopped", async () => {
  const w = world();
  const first = w.start();
  w.connect("offline");
  w.connect("polling");
  await vi.advanceTimersByTimeAsync(120_000);
  expect(w.server.posts).toBe(0);
  w.server.up = false;
  first.drafts.keep(first.drafts.owner("home"), "new", {
    content: { title: "", body: "one", files: [] },
    error: null,
    hold: new DraftHold(w.client),
  });
  await vi.advanceTimersByTimeAsync(6_000);
  expect(w.server.posts).toBe(1);
  first.stop();
  await vi.advanceTimersByTimeAsync(120_000);
  expect(w.server.posts).toBe(1);
});

it("knows its own text on the server when the app closed before the answer came", async () => {
  const w = world();
  const hold = new DraftHold(w.client);
  w.server.loseAnswers = true;
  await expect(hold.save({ title: "Plan", body: "last", files: [] })).rejects.toThrow();
  w.server.loseAnswers = false;
  await w.typed("last words", hold);
  w.start();
  await settle();
  expect(w.bodies()).toEqual(["last words"]);
  expect(w.say).toHaveBeenCalledTimes(1);
});

it("replaces nothing written elsewhere: the person is asked, once, and the text waits", async () => {
  const w = world();
  const hold = new DraftHold(w.client);
  await hold.save({ title: "Plan", body: "one", files: [] });
  await w.typed("typed here", hold);
  const [id, draft] = [...w.server.drafts][0]!;
  w.server.drafts.set(id, { ...draft, body: "from the phone", revision: 2 });
  const { drafts } = w.start();
  await settle();
  await vi.advanceTimersByTimeAsync(120_000);
  expect(w.bodies()).toEqual(["from the phone"]);
  expect(w.say.mock.calls).toEqual([[unsavedWords.choose("Plan")]]);
  const again = drafts.take(drafts.owner("home"), "new", w.client);
  expect(again?.content.body).toBe("typed here");
  expect(again?.hold.conflict).toBe(true);
});

it("makes a new draft when the old one is gone, and says so", async () => {
  const w = world();
  const hold = new DraftHold(w.client);
  await hold.save({ title: "", body: "one", files: [] });
  await w.typed("typed here", hold, "");
  w.server.drafts.clear();
  w.start();
  await settle();
  expect(w.bodies()).toEqual(["typed here"]);
  expect(w.say).toHaveBeenCalledWith("Your canvas is saved now, as a new draft.");
});

it("leaves a text to the editor that took it meanwhile", async () => {
  const w = world();
  await w.typed("last words");
  const { drafts } = w.start();
  const taken = drafts.take(drafts.owner("home"), "new", w.client);
  await taken?.saving;
  await settle();
  expect(w.texts.size).toBe(1);
  expect(w.say).not.toHaveBeenCalled();
});

it("sends nothing once the person has left", async () => {
  const w = world();
  w.server.up = false;
  await w.typed("Ana's words");
  const { drafts } = w.start();
  await settle();
  w.server.up = true;
  drafts.forget("home");
  await vi.advanceTimersByTimeAsync(120_000);
  expect(w.server.drafts.size).toBe(0);
});

it("saves the newer text when another page has written further since the last try", async () => {
  const w = world();
  w.server.up = false;
  await w.typed("first");
  w.start();
  await settle();
  await w.typed("last");
  w.server.up = true;
  await vi.advanceTimersByTimeAsync(5_000);
  expect(w.bodies()).toEqual(["last"]);
  expect(w.texts.size).toBe(0);
});

it("loses neither text when another page writes while an older one is being saved", async () => {
  const w = world();
  await w.typed("first");
  w.start();
  await w.typed("last");
  await settle();
  expect(w.bodies()).toEqual(["first", "last"]);
});

it("does not send a text taken and discarded while another one was being saved", async () => {
  const w = world();
  await w.typed("first");
  await w.typed("discarded", undefined, "Plan", "s2", "a:t1");
  const { drafts } = w.start();
  const owner = drafts.owner("home");
  const taken = drafts.take(owner, "a:t1", w.client);
  expect(taken?.content.body).toBe("discarded");
  drafts.done(owner, taken?.slot ?? "");
  await settle();
  expect(w.bodies()).toEqual(["first"]);
});

it("saves a second text kept while the first one was being saved", async () => {
  const w = world();
  await w.typed("first");
  const { drafts } = w.start();
  const second = { content: { title: "", body: "second", files: [] }, error: null, hold: new DraftHold(w.client) };
  drafts.keep(drafts.owner("home"), "new", second);
  await vi.advanceTimersByTimeAsync(65_000);
  expect(w.bodies()).toEqual(["first", "second"]);
});

it("says once that the server refused a text from before the app closed, with a long title cut short", async () => {
  const w = world();
  w.server.refuses = true;
  await w.typed("words", undefined, "x".repeat(300));
  const { drafts } = w.start();
  await settle();
  expect(w.say.mock.calls).toEqual([[`“${"x".repeat(60)}…” is not saved: the server refused it. Open New canvas to change it.`]]);
  // The editor says it itself as it closes; that starts another round.
  const told = { content: { title: "Told", body: "b", files: [] }, error: new Error("too long"), hold: new DraftHold(w.client) };
  drafts.keep(drafts.owner("home"), "new", told);
  await vi.advanceTimersByTimeAsync(65_000);
  expect(w.say).toHaveBeenCalledTimes(1);
  expect(w.texts.size).toBe(2);
});

it("says why when a limit is the reason, as changing the text wouldn't help", async () => {
  const w = world();
  w.server.full = true;
  await w.typed("words", undefined, "Plan");
  w.start();
  await settle();
  expect(w.say).toHaveBeenCalledTimes(1);
  expect(w.say.mock.calls[0]?.[0]).toMatch(/^“Plan” is not saved\. This account has reached its limit of 4 artifacts/i);
});
