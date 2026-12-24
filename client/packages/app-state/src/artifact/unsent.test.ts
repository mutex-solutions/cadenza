import { describe, expect, it } from "vitest";
import type { PostView, QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { sendWords, unsentWords, wordsKey, writingOn, type Words } from "./unsent.ts";
import { answerWords } from "./wording.ts";

const file = { sha256: "a", size: 1, type: "image/webp", name: "shot.webp" };
const post = (id: string, seq: number) => ({ id, seq, attachments: [{ index: 0, file }] }) as unknown as PostView;
const question = (extra: Partial<QuestionView> = {}) =>
  ({ id: "q", post_id: "p1", status: "open", text_html: "", ...extra }) as QuestionView;
const answer = (extra: Partial<ReplyView> = {}) => ({ id: "r", question: "q", post: "p1", delivered: true, ...extra }) as ReplyView;
const view = (posts: string[], questions: QuestionView[], replies: ReplyView[] = []) =>
  ({ posts: posts.map((id, i) => post(id, i + 1)), questions, replies }) as unknown as ThreadView;
const reader = (kept: Record<string, Words>) => (key: string) => kept[key] ?? {};

describe("a version something is written on", () => {
  const v = view(["p1", "p2"], [question(), question({ id: "loose", post_id: undefined })]);
  it("has an unsent answer, correction, request for changes or comment", () => {
    for (const key of [wordsKey.answer("q"), wordsKey.again("q"), wordsKey.changes("q"), wordsKey.comment("p1")]) {
      expect(writingOn(v, "p1", reader({ [key]: { text: "Hm" } }))).toBe(true);
      expect(writingOn(v, "p2", reader({ [key]: { text: "Hm" } }))).toBe(false);
    }
    expect(writingOn(v, "p1", reader({ q: { choice: "Yes" } }))).toBe(true);
  });
  it("is not one with only spaces, only a part, or an answer about no version", () => {
    expect(writingOn(v, "p1", reader({ q: { note: "  " }, "q.changes": { part: "0" }, loose: { note: "Hm" } }))).toBe(false);
  });
});

describe("words that can't be sent any more", () => {
  const why = (v: ThreadView, kept: Record<string, Words>, at = "p1") =>
    unsentWords(v, reader(kept), at).map((u) => [u.key, u.text, u.why]);
  const { newVersion, answered, closed } = answerWords.unsent;

  it("are none while the question is open or its answer can be corrected", () => {
    expect(why(view(["p1"], [question()]), { q: { note: "Hm" } })).toEqual([]);
    expect(why(view(["p1", "p2"], [question({ status: "answered" })], [answer()]), { "q.again": { note: "Hm" } })).toEqual([]);
  });
  it("are those of a review once a newer version is there, with the part they were about", () => {
    const kept = { "q.changes": { text: " Crop ", part: "0" }, "q.again": { text: "No" } };
    const out = [["q.changes", "shot.webp: Crop", newVersion]];
    expect(why(view(["p1", "p2"], [question({ review: true })]), { "q.changes": kept["q.changes"] })).toEqual(out);
    expect(why(view(["p1", "p2"], [question({ review: true, status: "dismissed" })]), { "q.changes": kept["q.changes"] })).toEqual(out);
    const done = view(["p1", "p2"], [question({ review: true, status: "answered" })], [answer()]);
    expect(why(done, { "q.again": kept["q.again"] })).toEqual([["q.again", "No", newVersion]]);
  });
  it("are those of a question answered or closed elsewhere", () => {
    const kept = { q: { choice: "Yes", note: "for now" } };
    expect(why(view(["p1"], [question({ status: "answered" })], [answer()]), kept)).toEqual([["q", "Yes\nfor now", answered]]);
    expect(why(view(["p1"], [question({ status: "dismissed" })]), kept)).toEqual([["q", "Yes\nfor now", closed]]);
    const waiting = view(["p1"], [question({ status: "answered" })], [answer({ delivered: false })]);
    expect(why(waiting, { "q.again": { note: "Hm" } })).toEqual([["q.again", "Hm", answered]]);
  });
  it("are a correction's once the agent's session has ended", () => {
    const v = view(["p1"], [question({ status: "answered" })], [answer({ session_ended: true })]);
    expect(why(v, { "q.again": { note: "Hm" } })).toEqual([["q.again", "Hm", answerWords.unsent.ended]]);
  });
  it("belong to one version, and are not those on their way", () => {
    const v = view(["p1", "p2"], [question({ status: "dismissed" })]);
    expect(why(v, { q: { note: "Hm" } }, "p2")).toEqual([]);
    expect(unsentWords(v, reader({ q: { note: "Hm" } }))).toHaveLength(1);
    expect(why(v, { q: { note: "Hm", sending: "1" } })).toEqual([]);
  });
});

describe("sending words", () => {
  it("keeps them until the server has them, and when it refuses", async () => {
    const kept: Words[] = [];
    const keep = (w: Words) => void kept.push(w);
    expect(await sendWords(keep, { note: "Hm" }, async () => 1)).toBe(1);
    expect(kept).toEqual([{ note: "Hm", sending: "1" }, {}]);
    await expect(sendWords(keep, { note: "Hm" }, () => Promise.reject(new Error("offline")))).rejects.toThrow("offline");
    expect(kept.at(-1)).toEqual({ note: "Hm" });
  });
});
