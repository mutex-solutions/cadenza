// Files attached to answers, comments and a decision that are sent together.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { FileRef, QuestionView, SendAnswersInput } from "@cadenza/app-transport/api";
import { threadView } from "@cadenza/app-transport/test/fakes";
import { Attaching } from "../artifact/attaching.ts";
import { attachWords } from "../artifact/attachWords.ts";
import { filesText, keptOf, queuedOf } from "../artifact/keptFiles.ts";
import { wordsKey, type Words } from "../artifact/unsent.ts";
import {
  answerBody,
  canSend,
  commentsOf,
  commentWords,
  endSpotTry,
  keepComment,
  keepSpotDraft,
  onSpots,
  queueAnswer,
  settleSpots,
  spotDraft,
  spotOnce,
  takeOut,
  waitingAnswer,
  type WordsStore,
} from "./queue.ts";
import { filesMayWait, sendQueue, waitingNow } from "./send.ts";

const ref = (name: string): FileRef => ({ sha256: `sha-${name}`, name, size: 3, type: "image/png" });
const files = (...names: string[]) => keptOf(names.map(ref));

function device(features: string[]) {
  const view = threadView("t_files");
  view.posts.push({ id: "p_1", title: "Plan", seq: 1, attachments: [], created_at: 1 });
  const q: QuestionView = { id: "q_1", post_id: "p_1", status: "open", waiting: false, text_html: "Which?", choices: ["A"], created_at: 1 };
  view.questions.push(q);
  const local = new Map<string, Words>();
  const store: WordsStore = { read: (k) => local.get(k) ?? {}, keep: (k, w) => void local.set(k, w) };
  const sent: SendAnswersInput[] = [];
  const client = {
    call: vi.fn(async (name: string, init?: unknown) => {
      if (name === "version") return { features: [...features] };
      sent.push((init as { body: SendAnswersInput }).body);
      return { send_id: "s", replies: [], open: 0, replayed: false };
    }),
  } as unknown as Parameters<typeof sendQueue>[0]["client"];
  const send = () => sendQueue({ client, store, view, postId: "p_1", refresh: async () => view });
  return { view, q, store, client, sent, send };
}

it("go with the answer and the comment they belong to", async () => {
  const { q, store, sent, send } = device(["questions", "queued-files"]);
  queueAnswer(store, q, { choice: "A", files: files("a.png") });
  keepComment(store, "p_1", { text: "Like this", files: [ref("b.png")] });
  await send();
  expect(sent[0]!.answers).toEqual([{ question_id: "q_1", choice: "A", files: [ref("a.png")] }]);
  expect(sent[0]!.comments).toMatchObject([{ text: "Like this", files: [ref("b.png")] }]);
  expect(store.read(wordsKey.answer("q_1"))).toEqual({});
});

it("never leave for a server that would drop them, and everything keeps waiting", async () => {
  const { q, store, sent, send } = device(["questions"]);
  queueAnswer(store, q, { choice: "A", files: files("a.png") });
  await expect(send()).rejects.toThrow(attachWords.notTogether);
  expect(sent).toEqual([]);
  expect(store.read(wordsKey.answer("q_1"))).toMatchObject({ choice: "A", queued: "1", files: files("a.png") });
});

it("stay on the device when the server went back to an older version since it was asked", async () => {
  const features = ["questions", "queued-files"];
  const { q, store, client, sent, send } = device(features);
  const words = { choice: "A", files: files("a.png") };
  await filesMayWait(client, words);
  queueAnswer(store, q, words);
  features.pop();
  await expect(send()).rejects.toThrow(attachWords.notTogether);
  expect(sent).toEqual([]);
  expect(store.read(wordsKey.answer(q.id))).toMatchObject({ queued: "1", files: words.files });
});

it("of a decision that go up first don't take along what was queued or changed after the press", async () => {
  const { view, store, client, sent } = device(["questions", "queued-files"]);
  keepComment(store, "p_1", { id: "c1", text: "First" });
  keepComment(store, "p_1", { id: "c2", text: "Second" });
  const pressed = waitingNow({ store, view, postId: "p_1" });
  keepComment(store, "p_1", { id: "c2", text: "Second, changed" });
  keepComment(store, "p_1", { id: "c3", text: "Later" });
  const review = { questionId: "q_r", verdict: "request_changes" as const, files: [ref("a.png")] };
  await sendQueue({ client, store, view, postId: "p_1", review, pressed, refresh: async () => view });
  expect(sent[0]!.comments?.map((c) => c.text)).toEqual(["First"]);
  expect(commentsOf((k) => store.read(k), "p_1").map((c) => c.text)).toEqual(["Second, changed", "Later"]);
});

it("ask nothing more of an older server when nothing has files", async () => {
  const { q, store, client, sent, send } = device(["questions"]);
  queueAnswer(store, q, { choice: "A" });
  await send();
  expect(sent[0]!.answers).toEqual([{ question_id: "q_1", choice: "A" }]);
  expect(client.call).not.toHaveBeenCalledWith("version");
});

it("say so before they are queued where the server is known not to take them, and wait where it can't be asked", async () => {
  const old = device(["questions"]);
  await expect(filesMayWait(old.client, { files: files("a.png") })).rejects.toThrow(attachWords.notTogether);
  await filesMayWait(old.client, {});
  const away = { call: () => Promise.reject(new Error("offline")) } as never;
  await filesMayWait(away, { files: files("a.png") });
});

it("are no answer by themselves, stay when an answer is taken out, and are counted while it waits", () => {
  const { q, store } = device([]);
  expect(canSend(q, { files: files("a.png") })).toBe(false);
  queueAnswer(store, q, { choice: "A", files: files("a.png", "b.png") });
  expect(waitingAnswer(q, store.read(wordsKey.answer("q_1")))).toBe("A · 2 files");
  takeOut(store, q);
  expect(answerBody(q, store.read(wordsKey.answer("q_1")))).toEqual({ files: [ref("a.png"), ref("b.png")] });
  keepComment(store, "p_1", { text: "", files: [ref("a.png")] });
  expect(commentsOf(store.read, "p_1").map(commentWords)).toEqual(["a.png"]);
  expect(commentWords({ id: "c", text: "", files: [ref("a.png"), ref("b.png"), ref("c.png")] })).toBe("a.png and 2 more");
  expect(commentWords({ id: "c", text: "Here", files: [ref("a.png")] })).toBe("Here · 1 file");
});

it("keeps a comment on a part when another writer used its send id", () => {
  const { view, store } = device([]);
  const spot = { attachment: 0 };
  keepSpotDraft(store, "p_1", spot, "Here");
  const { send_id } = spotOnce(store, "p_1", spot, { text: "Here" });
  view.replies.push({
    id: "r",
    thread: "t",
    post: "p_1",
    kind: "comment",
    send_id,
    delivered: false,
    created_at: 1,
    author: { id: "o_2", name: "Lea", handle: "lea", server: "" },
  });
  settleSpots(view, store);
  expect(spotDraft(store.read, "p_1", spot)).toBe("Here");
});

it("of a comment on a part outlive its words, go once they arrived, and stay when added after the try", () => {
  const { view, store } = device([]);
  const spot = { attachment: 0 };
  const read = (k: string) => store.read(k);
  const on = onSpots(store);
  const key = wordsKey.spot("p_1", spot);
  const attach = (kept?: string) => on.keep(key, { ...on.read(key), files: kept });
  attach(files("a.png"));
  expect(on.read(key).files).toBe(files("a.png"));
  keepSpotDraft(store, "p_1", spot, "Here");
  const body = spotOnce(store, "p_1", spot, { text: "Here", files: [ref("a.png")] });
  // Pressed again after a lost answer it is the same comment.
  expect(spotOnce(store, "p_1", spot, { text: "Here", files: [ref("a.png")] }).send_id).toBe(body.send_id);
  view.replies.push({ id: "r", thread: "t", post: "p_1", kind: "comment", send_id: body.send_id, delivered: false, created_at: 1 });

  const more = filesText([...JSON.parse(files("a.png")!), { id: "new", name: "b.png", size: 3, type: "image/png" }]);
  attach(more);
  settleSpots(view, store);
  expect(spotDraft(read, "p_1", spot)).toBe("Here");

  attach(files("a.png"));
  endSpotTry(store, "p_1", spot, body.send_id, "Here");
  expect(on.read(key).files).toBeUndefined();
  expect(spotDraft(read, "p_1", spot)).toBe("");
});

it("of a comment on one part stay with that part, not with the version or another picture beside it", () => {
  const { store } = device([]);
  const on = onSpots(store);
  const picture = (quote: string, x = 0.1) => ({ attachment: 0, block: "shots", quote, x, y: 0.2 });
  on.keep(wordsKey.spot("p_1", picture("Image 1: Before")), { files: files("a.png") });
  on.keep(wordsKey.comment("p_1"), { files: files("whole.png") });
  keepSpotDraft(store, "p_1", picture("Image 2"), "Too wide");

  const filesAt = (quote: string) => on.read(wordsKey.spot("p_1", picture(quote, 0.9))).files;
  expect([filesAt("Image 1: Before"), filesAt("Image 2")]).toEqual([files("a.png"), undefined]);
  expect(store.read(wordsKey.comment("p_1")).files).toBe(files("whole.png"));
  // Writing on the picture leaves its files; taking them off as well leaves nothing.
  keepSpotDraft(store, "p_1", picture("Image 1: Before"), "Too dark");
  expect(on.read(wordsKey.spot("p_1", picture("Image 1: Before")))).toEqual({ text: "Too dark", files: files("a.png") });
  on.keep(wordsKey.spot("p_1", picture("Image 1: Before")), {});
  expect(store.read(wordsKey.spots("p_1")).list).toContain("Too wide");
  expect(filesAt("Image 1: Before")).toBeUndefined();
});

it("kept for a part by an earlier version of the app are found, and kept once", () => {
  const { store } = device([]);
  const list = [{ id: "0:shots", text: "Half a thought", files: JSON.parse(files("a.png")!) as unknown }];
  store.keep(wordsKey.spots("p_1"), { list: JSON.stringify(list) });
  const on = onSpots(store);
  const key = wordsKey.spot("p_1", { attachment: 0, block: "shots", quote: "Image 2" });
  expect(on.read(key)).toEqual({ text: "Half a thought", files: files("a.png") });
  on.keep(key, { ...on.read(key), text: "A whole thought" });
  expect(JSON.parse(store.read(wordsKey.spots("p_1")).list!)).toHaveLength(1);
});

it("whose send got lost go to the agent picked since, not once more to the first one", async () => {
  const { view, q, store, client, sent } = device(["questions", "queued-files"]);
  queueAnswer(store, q, { choice: "A", to: "s_a", files: files("a.pdf") });
  keepComment(store, "p_1", { id: "c1", text: "Here", to: "s_a", files: [ref("b.pdf")] });
  const sessionFor = {
    answer: () => store.read(wordsKey.answer(q.id)).to ?? undefined,
    comment: (c: { to?: string }) => c.to,
  };
  const send = () => sendQueue({ client, store, view, postId: "p_1", refresh: async () => view, sessionFor });
  const answers = client.call;
  let lost = true;
  client.call = vi.fn(async (name: string, init?: unknown) => {
    const out = await (answers as (name: string, init?: unknown) => Promise<unknown>)(name, init);
    if (name === "send-answers" && lost) throw new ApiError("offline", "Can't reach the server.", 0);
    return out;
  }) as never;
  await expect(send()).rejects.toThrow("Can't reach");
  lost = false;
  store.keep(wordsKey.answer(q.id), { ...store.read(wordsKey.answer(q.id)), to: "s_b" });
  await send();
  const to = sent.map((s) => [s.answers?.[0]?.session_id, s.comments?.[0]?.session_id]);
  expect(to).toEqual([
    ["s_a", "s_a"],
    ["s_b", "s_a"],
  ]);
  expect(sent[1]!.send_id).not.toBe(sent[0]!.send_id);
});

it("of a comment follow the agent picked for it by now, also when the comment itself is the same", async () => {
  const { view, store, client, sent } = device(["questions", "queued-files"]);
  keepComment(store, "p_1", { id: "c1", text: "Here", files: [ref("b.pdf")] });
  let agent = "s_a";
  const sessionFor = { answer: () => undefined, comment: () => agent };
  const send = () => sendQueue({ client, store, view, postId: "p_1", refresh: async () => view, sessionFor });
  const call = client.call as unknown as ReturnType<typeof vi.fn>;
  call.mockImplementationOnce(async () => ({ features: ["queued-files"] }));
  call.mockImplementationOnce(async (_: string, init: { body: SendAnswersInput }) => {
    sent.push(init.body);
    throw new ApiError("offline", "Can't reach the server.", 0);
  });
  await expect(send()).rejects.toThrow("Can't reach");
  agent = "s_b";
  await send();
  expect(sent.map((s) => s.comments?.[0]?.session_id)).toEqual(["s_a", "s_b"]);
});

it.each([
  ["the same bytes under another name", "b.pdf"],
  ["the same file once more", "a.pdf"],
])("added after a try that got lost stay when that one shows up: %s", (_, name) => {
  const { view, store } = device([]);
  const spot = { attachment: 0 };
  const on = onSpots(store);
  const key = wordsKey.spot("p_1", spot);
  const first = ref("a.pdf");
  const kept = (id: string, r: FileRef) => ({ id, name: r.name, size: r.size, type: r.type, ref: r });
  keepSpotDraft(store, "p_1", spot, "Here");
  on.keep(key, { ...on.read(key), files: filesText([kept("1", first)]) });
  const { send_id } = spotOnce(store, "p_1", spot, { text: "Here", files: [first] });
  const more = kept("2", { ...first, name });
  on.keep(key, { ...on.read(key), files: filesText([kept("1", first), more]) });
  view.replies.push({ id: "r", thread: "t", post: "p_1", kind: "comment", send_id, delivered: false, created_at: 1 });
  settleSpots(view, store);
  expect(spotDraft((k) => store.read(k), "p_1", spot)).toBe("Here");
  // The answer to the try, come after all, takes only what went with it.
  endSpotTry(store, "p_1", spot, send_id, "Here");
  expect(on.read(key).files).toBe(filesText([more]));
});

describe("that waited longer than the server keeps them", () => {
  const HOUR = 3_600_000;
  beforeEach(() => void vi.useFakeTimers({ toFake: ["Date"] }));
  afterEach(() => void vi.useRealTimers());

  /** A phone: what it holds stays when the app starts anew. The server takes a file up to a day after it went up. */
  function phone() {
    const d = device(["questions", "queued-files"]);
    const held = new Map<string, string>();
    const upAt = new Map<string, number>();
    const start = () =>
      new Attaching<string>({
        send: async (_, f) => {
          upAt.set(ref(f.name).sha256, Date.now());
          return ref(f.name);
        },
        hold: async (source, f) => {
          held.set(f.id, source);
          return source;
        },
        restore: (f) => held.get(f.id),
        drop: (f) => void held.delete(f.id),
      });
    const call = d.client.call;
    d.client.call = (async (name: string, init: { body: SendAnswersInput }) => {
      const { answers = [], comments = [] } = init?.body ?? {};
      for (const f of [...answers, ...comments].flatMap((x) => x.files ?? []))
        if (Date.now() - (upAt.get(f.sha256) ?? 0) > 24 * HOUR) throw new ApiError("invalid", `file "${f.name}" is not uploaded`, 400);
      return (call as (name: string, init: unknown) => Promise<unknown>)(name, init);
    }) as never;
    const place = (key: string) => ({
      read: () => d.store.read(key).files,
      keep: (kept: string | undefined) => d.store.keep(key, { ...d.store.read(key), files: kept }),
    });
    const pick = (name: string) => ({ name, size: 3, type: "image/png", source: `bytes of ${name}` });
    /** Queues an answer and a comment, each with a new photo. */
    const queue = async () => {
      const all = start();
      for (const [key, name] of [
        [wordsKey.answer("q_1"), "a.png"],
        ["draft", "b.png"],
      ] as const) {
        all.add(place(key), [pick(name)]);
        await all.settle(place(key));
      }
      queueAnswer(d.store, d.q, { ...d.store.read(wordsKey.answer("q_1")), choice: "A" });
      keepComment(d.store, "p_1", { text: "Like this", files: queuedOf(d.store.read("draft")) });
      d.store.keep("draft", {});
    };
    const sendAll = (all: Attaching<string>) =>
      sendQueue({ client: d.client, store: d.store, view: d.view, postId: "p_1", refresh: async () => d.view, files: all });
    return { ...d, held, start, queue, sendAll, place, pick };
  }

  it("go up again from the device, also after the app was closed, and leave it once they are sent", async () => {
    const p = phone();
    await p.queue();
    vi.advanceTimersByTime(25 * HOUR);
    await p.sendAll(p.start());
    expect(p.sent).toHaveLength(1);
    expect(p.sent[0]!.answers![0]!.files).toEqual([ref("a.png")]);
    expect(p.sent[0]!.comments![0]!.files).toEqual([ref("b.png")]);
    expect(p.held.size).toBe(0);
    expect(commentsOf(p.store.read, "p_1")).toEqual([]);
  });

  it("hold everything back when the device has them no more, and are named, until they are added again", async () => {
    const p = phone();
    await p.queue();
    p.held.clear();
    vi.advanceTimersByTime(25 * HOUR);
    const all = p.start();
    await expect(p.sendAll(all)).rejects.toThrow("a.png, b.png waited more than a day");
    expect(p.sent).toEqual([]);
    const answer = p.place(wordsKey.answer("q_1"));
    expect(all.list(answer).map((f) => f.state)).toEqual(["gone"]);
    all.add(answer, [p.pick("a.png")]);
    await all.settle(answer);
    const [comment] = commentsOf(p.store.read, "p_1");
    keepComment(p.store, "p_1", { ...comment!, files: undefined });
    await p.sendAll(all);
    expect(p.sent[0]!.answers![0]!.files).toEqual([ref("a.png")]);
  });

  it("stay on the device while the send can't get through, and are not uploaded twice within the day", async () => {
    const p = phone();
    await p.queue();
    const call = p.client.call;
    p.client.call = (async (name: string, init: unknown) => {
      if (name === "send-answers") throw new ApiError("offline", "Can't reach the server.", 0);
      return (call as (name: string, init: unknown) => Promise<unknown>)(name, init);
    }) as never;
    await expect(p.sendAll(p.start())).rejects.toThrow("Can't reach");
    expect(p.held.size).toBe(2);
  });
});
