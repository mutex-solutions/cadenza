// Two presses of Send on one artifact, in one tab, in two, or after a lost answer: each thing arrives once.
import type { Client } from "@cadenza/app-transport";
import type { SendAnswersInput, ThreadView } from "@cadenza/app-transport/api";
import { expect, it, vi } from "vitest";
import { wordsKey, type Words } from "../artifact/unsent.ts";
import { commentsOf, dropComment, keepComment, type WordsStore } from "./queue.ts";
import type { SendQueue } from "./send.ts";

const review = { questionId: "q_r", verdict: "approve" } as const;

/** A server that stores a send and a comment once per id, as the real one does, and can hold or lose its answer. */
function world() {
  const kept = new Map<string, Words>();
  const store: WordsStore = { read: (key) => kept.get(key) ?? {}, keep: (key, words) => void kept.set(key, words) };
  const view = {
    thread: { id: "t_1" },
    posts: [{ id: "p_1", seq: 1, attachments: [] }],
    questions: [{ id: "q_r", post_id: "p_1", review: true, status: "open", created_at: 1 }],
    replies: [],
  } as unknown as ThreadView;
  const stored = new Map<string, string>();
  const at = { before: () => Promise.resolve(), after: () => Promise.resolve() };
  const call = async (_: string, { body }: { body: SendAnswersInput }) => {
    const { before, after } = at;
    await before();
    const same = stored.get(body.send_id);
    if (same && same !== JSON.stringify(body)) throw Object.assign(new Error("this send id was already used"), { status: 409 });
    stored.set(body.send_id, JSON.stringify(body));
    await after();
    return {
      send_id: body.send_id,
      replies: [...(body.comments ?? []).map(() => ({ reply: "r" })), ...(body.review ? [{ reply: "r", question_id: "q_r" }] : [])],
      open: 0,
    };
  };
  const o: SendQueue = { client: { call } as unknown as Pick<Client, "call">, store, view, postId: "p_1", refresh: async () => view };
  const sent = () => [...stored.values()].map((s) => JSON.parse(s) as SendAnswersInput);
  return {
    o,
    store,
    at,
    comments: () => {
      const all = sent().flatMap((b) => b.comments ?? []);
      return all
        .filter((c, i) => !c.send_id || all.findIndex((x) => x.send_id === c.send_id && x.text === c.text) === i)
        .map((c) => c.text);
    },
    sends: () => stored.size,
    verdicts: () => sent().filter((b) => b.review).length,
  };
}

/** Each tab has the code of its own; the store and the lock are the browser's. */
async function tab() {
  vi.resetModules();
  return (await import("./send.ts")).sendQueue;
}

function gate() {
  let open = () => {};
  const shut = new Promise<void>((done) => (open = done));
  return { shut, open };
}

function lock(): NonNullable<SendQueue["alone"]> {
  let last: Promise<unknown> = Promise.resolve();
  return (_, run) => {
    const mine = last.then(run, run);
    last = mine.catch(() => undefined);
    return mine;
  };
}

it.each([
  ["Send all, then Approve", undefined, review],
  ["Approve, then Send all", review, undefined],
])("sends a comment once in one tab: %s", async (_, first, second) => {
  const w = world();
  keepComment(w.store, "p_1", { text: "Only once" });
  const send = await tab();
  const { shut, open } = gate();
  w.at.before = () => shut;
  const presses = [send({ ...w.o, review: first }), send({ ...w.o, review: second })];
  open();
  await Promise.all(presses);
  expect(w.comments()).toEqual(["Only once"]);
  expect(w.verdicts()).toBe(1);
});

it.each([
  ["Send all, then Approve", undefined, review],
  ["Approve, then Send all", review, undefined],
])("sends a comment once from two tabs: %s", async (_, first, second) => {
  const w = world();
  keepComment(w.store, "p_1", { text: "Only once" });
  const [one, two] = [await tab(), await tab()];
  const alone = lock();
  const { shut, open } = gate();
  w.at.before = () => shut;
  const presses = [one({ ...w.o, alone, review: first }), two({ ...w.o, alone, review: second })];
  open();
  await Promise.all(presses);
  expect(w.comments()).toEqual(["Only once"]);
  expect(w.verdicts()).toBe(1);
});

it("sends a comment once from two tabs of a browser without locks, while the first send is still on its way", async () => {
  const w = world();
  keepComment(w.store, "p_1", { text: "Only once" });
  const [one, two] = [await tab(), await tab()];
  const { shut, open } = gate();
  w.at.before = () => shut;
  const all = one(w.o);
  await vi.waitFor(() => expect(w.store.read(wordsKey.send("t_1")).send_id).toBeTruthy());
  w.at.before = () => Promise.resolve();
  await two({ ...w.o, review });
  open();
  await all;
  expect(w.comments()).toEqual(["Only once"]);
  expect(w.verdicts()).toBe(1);
});

it("sends a comment under one id from two tabs when the second hasn't heard yet that it went", async () => {
  const w = world();
  keepComment(w.store, "p_1", { text: "Only once" });
  // A browser passes storage on to its other tabs a moment later, and may give them the lock before that.
  const queue = w.store.read(wordsKey.comments("p_1"));
  const alone = lock();
  await (
    await tab()
  )({ ...w.o, alone });
  const behind = new Map<string, Words>([[wordsKey.comments("p_1"), queue]]);
  const store: WordsStore = { read: (key) => behind.get(key) ?? {}, keep: (key, words) => void behind.set(key, words) };
  await (
    await tab()
  )({ ...w.o, alone, store });
  expect(w.sends()).toBe(2);
  expect(w.comments()).toEqual(["Only once"]);
});

it("sends again with its own id what may still be on its way, and only the rest with a new one", async () => {
  const w = world();
  keepComment(w.store, "p_1", { text: "First" });
  const send = await tab();
  w.at.after = () => Promise.reject(new Error("lost"));
  await expect(send(w.o)).rejects.toThrow("lost");
  w.at.after = () => Promise.resolve();
  keepComment(w.store, "p_1", { text: "Second" });
  // The artifact read again doesn't show the first send yet.
  expect(await send({ ...w.o, review })).toEqual({ sent: 3, open: 0, to: [] });
  expect(w.comments()).toEqual(["First", "Second"]);
  expect(w.store.read(wordsKey.send("t_1"))).toEqual({});
});

it("doesn't send again what you took out after a send that failed", async () => {
  const w = world();
  keepComment(w.store, "p_1", { text: "Too harsh" });
  const send = await tab();
  w.at.before = () => Promise.reject(new Error("offline"));
  await expect(send(w.o)).rejects.toThrow("offline");
  w.at.before = () => Promise.resolve();
  dropComment(w.store, "p_1", commentsOf(w.store.read, "p_1")[0]!.id);
  await send({ ...w.o, review });
  expect(w.comments()).toEqual([]);
  expect(w.verdicts()).toBe(1);
});

it("leaves no half changed words of a comment that was sent", async () => {
  const w = world();
  keepComment(w.store, "p_1", { text: "Too long" });
  const half = `${commentsOf(w.store.read, "p_1")[0]!.id}.edit`;
  w.store.keep(half, { text: "Too long by half" });
  const send = await tab();
  await send({ ...w.o, review });
  expect(w.comments()).toEqual(["Too long"]);
  expect(w.store.read(half)).toEqual({});
});

it("sends nothing when the device has no room to keep the id of the send", async () => {
  const w = world();
  keepComment(w.store, "p_1", { text: "Still here" });
  const full: WordsStore = { read: w.store.read, keep: (key, words) => (key.endsWith(".send") ? undefined : w.store.keep(key, words)) };
  await expect((await tab())({ ...w.o, store: full })).rejects.toThrow("out of storage");
  expect(w.comments()).toEqual([]);
  expect(commentsOf(w.store.read, "p_1")).toHaveLength(1);
});

it("sends a third time only once the second send is over", async () => {
  const w = world();
  const send = await tab();
  const gates = [gate(), gate(), gate()];
  let arrived = 0;
  w.at.before = () => gates[arrived++]!.shut;
  keepComment(w.store, "p_1", { text: "First" });
  const one = send(w.o);
  const two = send({ ...w.o, review });
  gates[0]!.open();
  await one;
  await vi.waitFor(() => expect(arrived).toBe(2));
  keepComment(w.store, "p_1", { text: "Third" });
  const three = send(w.o);
  for (let i = 0; i < 50; i++) await new Promise((next) => setTimeout(next)); // every turn it could have used
  expect(arrived).toBe(2);
  gates[1]!.open();
  gates[2]!.open();
  await Promise.all([two, three]);
  expect(w.comments()).toEqual(["First", "Third"]);
  expect(w.verdicts()).toBe(1);
});
