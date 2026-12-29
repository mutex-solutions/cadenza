// One press on either app: which words left the device, and which must still be there?
import { expect, it, vi } from "vitest";
import { createClient } from "@cadenza/app-transport";
import type { QuestionView, SendAnswersInput } from "@cadenza/app-transport/api";
import { threadView } from "@cadenza/app-transport/test/fakes";
import { wordsKey, type Words } from "../artifact/unsent.ts";
import { serverHas } from "../serverFeatures.ts";
import { askedOn } from "./order.ts";
import { commentsOf, keepComments, queueRecommended, type WordsStore } from "./queue.ts";
import { sendQueue, settleSend, type SendQueue } from "./send.ts";

function device() {
  const view = threadView("t_one");
  const postId = "p_one";
  view.posts.push({ id: postId, title: "Plan", seq: 1, attachments: [], created_at: 1 });
  const local = new Map<string, Words>();
  const store: WordsStore = {
    read: (key) => local.get(key) ?? {},
    keep: (key, words) => local.set(key, words),
  };
  const calls: SendAnswersInput[] = [];
  const client: SendQueue["client"] = {
    call: async (_name: string, init?: unknown) => {
      calls.push((init as { body: SendAnswersInput }).body);
      throw new Error("Lost response");
    },
  };
  const send: SendQueue = { client, store, view, postId, refresh: async () => view };
  const review = { questionId: "q_review", verdict: "request_changes", text: "Keep the legend" } as const;
  const question = (id: string): QuestionView => ({ id, post_id: postId, status: "open", waiting: false, text_html: id, created_at: 1 });
  view.questions.push({ ...question(review.questionId), review: true });
  return { send, view, postId, store, calls, review, question };
}

it("keeps the owner's queue when an invited person used the same send id", async () => {
  const { send, view, store, postId, calls, review } = device();
  const key = wordsKey.changes(review.questionId);
  store.keep(key, { text: review.text });
  await expect(sendQueue({ ...send, review })).rejects.toThrow("Lost response");
  view.replies.push({
    id: "r_other",
    thread: view.thread.id,
    post: postId,
    kind: "note",
    send_id: calls[0]!.send_id,
    author: { id: "o_2", name: "Lea", handle: "lea", server: "" },
    text: "Nice chart",
    delivered: false,
    created_at: 2,
  });
  settleSend(view, store);
  expect(store.read(key).text).toBe(review.text);
});

it("keeps a member's answer on retry if the owner took it back before the agent read it", async () => {
  const { send, view, store, calls, question } = device();
  view.questions.push(question("q_one"));
  store.keep("q_one", { note: "Wait for parts", queued: "1" });
  await expect(sendQueue(send)).rejects.toThrow("Lost response");
  // The question is open again. Retrying with the same id returns the original receipt, not a new answer.
  const receipt = { send_id: calls[0]!.send_id, replayed: true, open: 1, replies: [{ reply: "r_old", question_id: "q_one" }] };
  const client = createClient({ fetch: async () => Response.json(receipt) });
  const result = await sendQueue({ ...send, client }).catch(() => undefined);
  expect({ sent: result?.sent, words: store.read("q_one").note }).toMatchObject({ words: "Wait for parts" });
});

it("doesn't send an answer again once the agent took its question back", async () => {
  const { send, view, postId, store, calls, question } = device();
  const asked = question("q_one");
  view.questions.push(asked);
  store.keep(wordsKey.answer("q_one"), { note: "Wait for parts", queued: "1" });
  await expect(sendQueue(send)).rejects.toThrow("Lost response");
  expect(calls[0]!.answers).toHaveLength(1);
  asked.status = "withdrawn";
  keepComments(store, postId, [{ id: "c_one", text: "And this" }]);
  await expect(sendQueue(send)).rejects.toThrow("Lost response");
  expect(calls).toHaveLength(2);
  expect(calls[1]!.answers ?? []).toEqual([]);
  expect(calls[1]!.send_id).not.toBe(calls[0]!.send_id);
});

it("clears only replies still present on replay and retires the old send id", async () => {
  const { send, view, store, calls, question, postId } = device();
  for (const id of ["one", "two"]) {
    view.questions.push(question(id));
    store.keep(id, { note: id, queued: "1" });
  }
  await expect(sendQueue(send)).rejects.toThrow("Lost response");
  const send_id = calls[0]!.send_id;
  view.replies.push({
    id: "r1",
    thread: view.thread.id,
    post: postId,
    kind: "answer",
    question: "one",
    send_id,
    delivered: false,
    created_at: 2,
  });
  const receipt = {
    send_id,
    replayed: true,
    open: 0,
    replies: [
      { reply: "r1", question_id: "one" },
      { reply: "r2", question_id: "two" },
    ],
  };
  const client = createClient({ fetch: async () => Response.json(receipt) });
  const refresh = async () => {
    settleSend(view, store);
    return view;
  };
  await expect(sendQueue({ ...send, client, refresh })).rejects.toThrow("taken back");
  expect(store.read("one").note).toBeUndefined();
  expect(store.read("two")).toMatchObject({ note: "two", queued: "1" });
  await expect(sendQueue(send)).rejects.toThrow("Lost response");
  expect(calls[1]!.send_id).not.toBe(send_id);
  expect(calls[1]!.answers?.map((a) => a.question_id)).toEqual(["two"]);
});

it("retires the comment receipt too when the comment was taken back", async () => {
  const { send, store, calls, postId } = device();
  keepComments(store, postId, [{ id: "comment-1", text: "Here" }]);
  await expect(sendQueue(send)).rejects.toThrow("Lost response");
  const receipt = { send_id: calls[0]!.send_id, replayed: true, open: 1, replies: [{ reply: "r_old" }] };
  const client = createClient({ fetch: async () => Response.json(receipt) });
  await expect(sendQueue({ ...send, client })).rejects.toThrow("taken back");
  await expect(sendQueue(send)).rejects.toThrow("Lost response");
  expect(calls[1]!.comments?.[0]?.text).toBe("Here");
  expect(calls[1]!.comments?.[0]?.send_id).not.toBe("comment-1");
});

it("never fills a proposal or review among sixty picks on web or phone", async () => {
  const { send, view, postId, store, calls, question } = device();
  for (let i = 1; i <= 60; i++) {
    const q = { ...question(`q_${i}`), n: i };
    view.questions.push(i === 47 ? { ...q, proposal_html: "Discard the originals" } : { ...q, choices: ["A", "B"], recommend: "A" });
  }
  store.keep(wordsKey.answer("q_48"), { note: "Not decided yet" });
  expect(queueRecommended(store, askedOn(view, postId, store.read))).toBe(58);
  expect(calls).toHaveLength(0);
  await expect(sendQueue(send)).rejects.toThrow("Lost response");
  expect(calls).toHaveLength(1);
  const sent = calls[0]!;
  expect(sent.review).toBeUndefined();
  expect(sent.answers).toHaveLength(58);
  expect(sent.answers?.every((a) => a.choice === "A" && !a.decision && a.question_id !== "q_47" && a.question_id !== "q_48")).toBe(true);
});

it("keeps a revised request for changes when an earlier send turns up after a lost receipt", async () => {
  const { send, view, store, review, postId, calls } = device();
  const key = wordsKey.changes(review.questionId);
  keepComments(store, postId, [{ id: "n1", text: "See the key below the figure" }]);
  store.keep(key, { text: review.text });
  await expect(sendQueue({ ...send, review })).rejects.toThrow("Lost response");
  store.keep(key, { text: "Keep the legend and fix its units" });
  view.replies.push({
    id: "r_note",
    thread: view.thread.id,
    post: postId,
    kind: "note",
    send_id: calls[0]!.send_id,
    text: "See the key below the figure",
    delivered: false,
    created_at: 2,
  });
  view.questions[0]!.status = "answered";
  view.replies.push({
    id: "r_first",
    thread: view.thread.id,
    post: postId,
    kind: "answer",
    question: review.questionId,
    send_id: calls[0]!.send_id,
    text: review.text,
    verdict: review.verdict,
    delivered: false,
    created_at: 2,
  });
  expect(settleSend(view, store)).toBe(true);
  expect(store.read(key).text).toBe("Keep the legend and fix its units");
});

it("keeps a request for changes that got an artifact while its send had no answer", async () => {
  const { send, view, store, review, postId, calls } = device();
  const key = wordsKey.changes(review.questionId);
  const artifacts = '[{"id":"t_1","title":"Price list"}]';
  store.keep(key, { text: review.text });
  await expect(sendQueue({ ...send, review })).rejects.toThrow("Lost response");
  store.keep(key, { text: review.text, artifacts });
  view.replies.push({
    id: "r_first",
    thread: view.thread.id,
    post: postId,
    kind: "answer",
    question: review.questionId,
    send_id: calls[0]!.send_id,
    text: review.text,
    verdict: review.verdict,
    delivered: false,
    created_at: 2,
  });
  expect(settleSend(view, store)).toBe(true);
  expect(store.read(key).artifacts).toBe(artifacts);
});

it("does not send a verdict with only the first hundred comments", async () => {
  const { send, store, postId, calls, review } = device();
  const comments = Array.from({ length: 101 }, (_, i) => ({ id: `n${i}`, text: `Change ${i}` }));
  keepComments(store, postId, comments);
  await Promise.allSettled([sendQueue({ ...send, review })]);
  expect(calls.map((c) => ({ verdict: c.review?.verdict, comments: c.comments?.length }))).toEqual([]);
  expect(commentsOf(store.read, postId)).toEqual(comments);
});

it("does not enable queue actions on an old server without the questions feature", async () => {
  const call = vi
    .fn()
    .mockResolvedValueOnce({ server: "0.3.3" })
    .mockResolvedValueOnce({ features: ["undo-deny"] })
    .mockResolvedValueOnce({ features: ["questions"] });
  const client = { call };
  expect(await serverHas(client, "questions")).toBe(false);
  expect(await serverHas(client, "questions")).toBe(false);
  expect(await serverHas(client, "questions")).toBe(true);
  expect(call.mock.calls).toEqual([["version"], ["version"], ["version"]]);
});
