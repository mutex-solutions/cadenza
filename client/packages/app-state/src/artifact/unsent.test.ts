import { describe, expect, it } from "vitest";
import type { PostView, QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import {
  holdsWords,
  keepWhileSending,
  lastTry,
  sameWords,
  sendWords,
  stillThere,
  unsentWords,
  wordsKey,
  writingOn,
  written,
  type Words,
} from "./unsent.ts";
import { answerWords } from "./wording.ts";
import { leftWords } from "../questions/queue.ts";

const file = { sha256: "a", size: 1, type: "image/webp", name: "shot.webp" };
const post = (id: string, seq: number) =>
  ({
    id,
    seq,
    attachments: [
      { index: 0, file },
      { index: 1, file: { ...file, name: "other.webp" } },
      {
        index: 2,
        data: {
          slots: [
            { name: "a", label: "A" },
            { name: "b", label: "B" },
          ],
        },
      },
    ],
  }) as unknown as PostView;
const question = (extra: Partial<QuestionView> = {}) =>
  ({ id: "q", post_id: "p1", status: "open", text_html: "", ...extra }) as QuestionView;
const answer = (extra: Partial<ReplyView> = {}) =>
  ({ id: "r", kind: "answer", question: "q", post: "p1", delivered: true, ...extra }) as ReplyView;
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
    unsentWords(v, reader(kept), at).unsent.map((u) => [u.key, u.text, u.why]);
  const { newVersion, answered, closed } = answerWords.unsent;

  it("shows a queued answer for copying when only viewing an open question", () => {
    const v = view(["p1"], [question()]);
    const kept = reader({ q: { choice: "Yes", note: "After lunch", queued: "1" } });
    const owner = { name: "Lea", handle: "lea" };
    expect(unsentWords(v, kept, "p1", owner, true)).toMatchObject({
      arrived: [],
      unsent: [{ key: "q", text: "Yes\nAfter lunch", why: expect.stringContaining("only view") }],
    });
    expect(unsentWords(v, kept, "p1", owner)).toEqual({ unsent: [], arrived: [] });
  });

  it("are every comment too, of any version, for who may only view", () => {
    const v = view(["p1", "p2"], [question()]);
    const kept = reader({
      q: { note: "After lunch" },
      "p1.comment": { text: "Too long" },
      "p1.comments": {
        list: JSON.stringify([
          { id: "c_1", text: "Shorter" },
          { id: "c_2", text: "This one", part: "0", files: [file] },
        ]),
      },
      "p2.spots": { list: JSON.stringify([{ id: "1", text: "Crop it" }]) },
      "p2.comment": { text: "On its way", sending: "1" },
    });
    const owner = { name: "Lea", handle: "lea" };
    const left = leftWords(v, kept, "p2", owner, true);
    expect(left.unsent.map((u) => [u.key, u.text])).toEqual([
      ["p1.comment", "Too long"],
      ["p1.comments", "Shorter\n\nshot.webp: This one\nFiles: shot.webp"],
      ["p2.spots/1", "other.webp: Crop it"],
    ]);
    expect(leftWords(v, kept, "p2", owner, false)).toEqual({ unsent: [], arrived: [] });
  });

  it("keeps unfinished comments on a superseded review, not the queue or a send in progress", () => {
    const v = view(["p1", "p2"], [question({ review: true, status: "replaced" })]);
    const spot = { attachment: 2, block: "a", quote: "Make it so" };
    const drafts = [
      { id: "2:a:", text: "Why?", spot },
      { id: "-1:text:Summary:", text: "Keep" },
    ];
    const read = reader({
      "p1.comment": { text: "On its way", sending: "1" },
      "p1.comments": { list: JSON.stringify([{ id: "c", text: "Waiting" }]) },
      "p1.spots": { list: JSON.stringify(drafts) },
      "p2.comment": { text: "New" },
    });
    expect(leftWords(v, read, "p2").unsent).toEqual([
      { key: "p1.spots/2:a:", text: "“Make it so” in A: Why?", why: newVersion },
      { key: "p1.spots/-1:text:Summary:", text: "Summary: Keep", why: newVersion },
    ]);
  });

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
    const elsewhere = view(["p1"], [question({ status: "answered" })], [answer({ choice: "Yes", text: "not today" })]);
    expect(why(elsewhere, kept)).toEqual([["q", "Yes\nfor now", answered]]);
    expect(why(view(["p1"], [question({ status: "dismissed" })]), kept)).toEqual([["q", "Yes\nfor now", closed]]);
    const waiting = view(["p1"], [question({ status: "answered" })], [answer({ delivered: false })]);
    expect(why(waiting, { "q.again": { note: "Hm" } })).toEqual([["q.again", "Hm", answered]]);
  });

  const keptAnswers: { name: string; kept: Record<string, Words>; stored: Partial<ReplyView> }[] = [
    { name: "a picked choice", kept: { q: { choice: "Yes", note: " \t" } }, stored: { choice: "Yes" } },
    {
      name: "a choice with a note",
      kept: { q: { choice: "Yes", note: "  **Monday**\r\nTuesday  " } },
      stored: { choice: "Yes", text: "**Monday**\nTuesday" },
    },
    {
      name: "a request for changes",
      kept: { "q.changes": { text: "  Please crop it  " } },
      stored: { verdict: "request_changes", text: "Please crop it" },
    },
    {
      name: "a request for changes pointing at a part",
      kept: { "q.changes": { text: "Crop it", part: "0" } },
      stored: { verdict: "request_changes", text: "Crop it", spot: { attachment: 0 } },
    },
    {
      name: "a request for changes naming the part in its text on an older server",
      kept: { "q.changes": { text: "Crop it", part: "0" } },
      stored: { verdict: "request_changes", text: "On shot.webp: Crop it" },
    },
    {
      name: "a correction",
      kept: { "q.again": { note: "  Tuesday " } },
      stored: { id: "r2", correction: true, delivered: false, text: "Tuesday" },
    },
    {
      name: "a correction already picked up after its response was lost",
      kept: { "q.again": { note: "Tuesday", failed: "1" } },
      stored: { id: "r2", correction: true, text: "Tuesday" },
    },
  ];
  it.each(keptAnswers)("are none when the server already has $name", ({ kept, stored }) => {
    const replies = stored.correction ? [answer({ text: "Monday" }), answer(stored)] : [answer(stored)];
    const v = view(["p1"], [question({ status: "answered", review: !!stored.verdict })], replies);
    expect(unsentWords(v, reader(kept), "p1")).toEqual({ unsent: [], arrived: Object.keys(kept) });
  });

  const differentAnswers: { name: string; kept: Record<string, Words>; stored: Partial<ReplyView>; text: string }[] = [
    {
      name: "a different choice with the same note",
      kept: { q: { choice: "Yes", note: "Today" } },
      stored: { choice: "No", text: "Today" },
      text: "Yes\nToday",
    },
    {
      name: "a note referencing the question rather than an answer",
      kept: { q: { note: "Monday" } },
      stored: { kind: "note", text: "Monday" },
      text: "Monday",
    },
    {
      name: "different review text",
      kept: { "q.changes": { text: "Crop it" } },
      stored: { verdict: "request_changes", text: "Move it" },
      text: "Crop it",
    },
    {
      name: "an approval with the same text",
      kept: { "q.changes": { text: "Crop it" } },
      stored: { verdict: "approve", text: "Crop it" },
      text: "Crop it",
    },
    {
      name: "the same review text on a different part",
      kept: { "q.changes": { text: "Crop it", part: "0" } },
      stored: { verdict: "request_changes", text: "Crop it", spot: { attachment: 1 } },
      text: "shot.webp: Crop it",
    },
    {
      name: "different review text on the same part",
      kept: { "q.changes": { text: "Crop it", part: "0" } },
      stored: { verdict: "request_changes", text: "Move it", spot: { attachment: 0 } },
      text: "shot.webp: Crop it",
    },
    {
      name: "a different block of the same attachment",
      kept: { "q.changes": { text: "Crop it", part: "2:a" } },
      stored: { verdict: "request_changes", text: "Crop it", spot: { attachment: 2, block: "b" } },
      text: "A: Crop it",
    },
    {
      name: "a smaller spot on the same attachment",
      kept: { "q.changes": { text: "Crop it", part: "0" } },
      stored: { verdict: "request_changes", text: "Crop it", spot: { attachment: 0, x: 0.5, y: 0.5 } },
      text: "shot.webp: Crop it",
    },
    {
      name: "the same review text with no part",
      kept: { "q.changes": { text: "Crop it", part: "0" } },
      stored: { verdict: "request_changes", text: "Crop it" },
      text: "shot.webp: Crop it",
    },
    {
      name: "the same text in the first answer rather than a correction",
      kept: { "q.again": { note: "Monday", failed: "1" } },
      stored: { delivered: false, text: "Monday" },
      text: "Monday",
    },
  ];
  it.each(differentAnswers)("keeps the draft when the server has $name", ({ kept, stored, text }) => {
    const q = question({ status: "answered", review: !!stored.verdict });
    expect(unsentWords(view(["p1"], [q], [answer(stored)]), reader(kept))).toEqual({
      unsent: [{ key: Object.keys(kept)[0], question: q, text, why: answered }],
      arrived: [],
    });
  });

  it("matches a kept first answer against the first reply even after a correction", () => {
    const q = question({ status: "answered" });
    const v = view(["p1"], [q], [answer({ text: "Monday" }), answer({ id: "r2", correction: true, text: "Tuesday" })]);
    expect(unsentWords(v, reader({ q: { note: "Monday" } }))).toEqual({ unsent: [], arrived: ["q"] });
    expect(unsentWords(v, reader({ q: { note: "Tuesday" } }))).toEqual({
      unsent: [{ key: "q", question: q, text: "Tuesday", why: answered }],
      arrived: [],
    });
  });

  it("does not match a legacy part label from a different version", () => {
    const q = question({ status: "answered", review: true });
    const v = view(
      ["p1", "p2"],
      [q],
      [
        answer({ verdict: "request_changes", text: "On second.webp: Crop it" }),
        answer({ id: "r2", post: "p2", correction: true, verdict: "approve" }),
      ],
    );
    v.posts[1]!.attachments = [{ index: 0, file: { ...file, name: "second.webp" } }];
    expect(unsentWords(v, reader({ "q.changes": { text: "Crop it", part: "0" } }), "p1")).toEqual({
      unsent: [{ key: "q.changes", question: q, text: "shot.webp: Crop it", why: answered }],
      arrived: [],
    });
  });

  it.each(["Monday", "Tuesday"])("keeps a lost correction back to %s when the latest correction differs", (text) => {
    const q = question({ status: "answered" });
    const v = view(
      ["p1"],
      [q],
      [
        answer({ text: "Monday" }),
        answer({ id: "r2", correction: true, text: "Tuesday" }),
        answer({ id: "r3", correction: true, delivered: false, text: "Wednesday" }),
      ],
    );
    expect(unsentWords(v, reader({ "q.again": { note: text, failed: "1" } }))).toEqual({
      unsent: [{ key: "q.again", question: q, text, why: answered }],
      arrived: [],
    });
  });

  it("clears a matching draft offscreen without affecting the visible version", () => {
    const v = view(["p1", "p2"], [question({ status: "answered" })], [answer({ text: "Monday" })]);
    expect(unsentWords(v, reader({ q: { note: "Monday" } }), "p2")).toEqual({ unsent: [], arrived: ["q"] });
    expect(unsentWords(v, reader({ q: { note: "Tuesday" } }), "p2")).toEqual({ unsent: [], arrived: [] });
    expect(why(v, { q: { note: "Tuesday" } })).toEqual([["q", "Tuesday", answered]]);
  });

  it("clears a v0.3.2 review correction already picked up when a newer version closes the form", () => {
    const q = question({ status: "answered", review: true });
    const v = view(
      ["p1", "p2"],
      [q],
      [answer({ verdict: "approve" }), answer({ id: "r2", correction: true, verdict: "request_changes", text: "Crop it" })],
    );
    expect(unsentWords(v, reader({ "q.again": { text: "Crop it" } }), "p1")).toEqual({ unsent: [], arrived: ["q.again"] });
  });
  it("does not clear an editable correction just because it repeats the last delivered one", () => {
    const v = view(["p1"], [question({ status: "answered" })], [answer({ correction: true, text: "Tuesday" })]);
    expect(unsentWords(v, reader({ "q.again": { note: "Tuesday" } }))).toEqual({ unsent: [], arrived: [] });
  });
  it("are a correction's once the agent's session has ended", () => {
    const v = view(["p1"], [question({ status: "answered" })], [answer({ session_ended: true })]);
    expect(why(v, { "q.again": { note: "Hm" } })).toEqual([["q.again", "Hm", answerWords.unsent.ended]]);
  });
  it("clears a correction the agent has once its session has ended, instead of calling it unsent", () => {
    const v = view(["p1"], [question({ status: "answered" })], [answer({ correction: true, text: "Tuesday", session_ended: true })]);
    expect(unsentWords(v, reader({ "q.again": { note: "Tuesday" } }))).toEqual({ unsent: [], arrived: ["q.again"] });
  });
  it("belong to one version, and are not those on their way", () => {
    const v = view(["p1", "p2"], [question({ status: "dismissed" })]);
    expect(why(v, { q: { note: "Hm" } }, "p2")).toEqual([]);
    expect(unsentWords(v, reader({ q: { note: "Hm" } })).unsent).toHaveLength(1);
    expect(why(v, { q: { note: "Hm", sending: "1" } })).toEqual([]);
  });
});

describe("a comment whose send failed", () => {
  const v = view(["p1", "p2"], [], [answer({ kind: "note", question: undefined, text: "Add numbers\r\nplease" })]);
  const arrived = (kept: Record<string, Words>) => unsentWords(v, reader(kept)).arrived;
  const failed = { text: " Add numbers\nplease ", failed: "1" };
  it("has arrived when its version has it", () => {
    expect(arrived({ "p1.comment": failed })).toEqual(["p1.comment"]);
  });
  it("stays when it is on another version, says something else, is on its way again, or never failed", () => {
    expect(arrived({ "p2.comment": failed })).toEqual([]);
    expect(arrived({ "p1.comment": { ...failed, text: "Add number" } })).toEqual([]);
    expect(arrived({ "p1.comment": { ...failed, sending: "1" } })).toEqual([]);
    expect(arrived({ "p1.comment": { text: failed.text } })).toEqual([]);
  });
  it("is told by its id where it has one, so the same words sent earlier don't count", () => {
    const byId = view(["p1"], [], [answer({ kind: "note", question: undefined, text: "Add numbers", send_id: "s_first" })]);
    const kept = (send_id: string) => reader({ "p1.comment": { text: "Add numbers", failed: "1", send_id, body: "{}" } });
    expect(unsentWords(byId, kept("s_second")).arrived).toEqual([]);
    expect(unsentWords(byId, kept("s_first")).arrived).toEqual(["p1.comment"]);
    // Nor do those an older app sent without an id.
    expect(unsentWords(v, reader({ "p1.comment": { ...failed, send_id: "s_second", body: "{}" } })).arrived).toEqual([]);
  });
});

describe("sending words", () => {
  it.each([
    ["arrives", async () => 1],
    ["fails", () => Promise.reject(new Error("offline"))],
  ])("leaves what was written meanwhile when the send %s", async (_name, end) => {
    let kept: Words = { note: "sent" };
    const keep = keepWhileSending(
      () => kept,
      (w) => (kept = w),
      kept,
    );
    const done = sendWords(keep, kept, async () => {
      expect(kept.sending).toBe("1");
      kept = { note: "next" };
      return end();
    }).catch(() => undefined);
    await done;
    expect(kept).toEqual({ note: "next" });
  });
  it("keeps them until the server has them, and when it refuses", async () => {
    const kept: Words[] = [];
    const keep = (w: Words) => void kept.push(w);
    expect(await sendWords(keep, { note: "Hm" }, async () => 1)).toBe(1);
    expect(kept).toEqual([{ note: "Hm", sending: "1" }, {}]);
    await expect(sendWords(keep, { note: "Hm" }, () => Promise.reject(new Error("offline")))).rejects.toThrow("offline");
    expect(kept.at(-1)).toEqual({ note: "Hm", failed: "1" });
  });
  it("send a comment under one id until it says something else", async () => {
    let kept: Words = { text: "Shorter" };
    const atDispatch: Words[] = [];
    const press = async (text: string, end: () => Promise<unknown>) => {
      const words = { ...kept, text };
      const keep = keepWhileSending(
        () => kept,
        (w) => (kept = w),
        words,
      );
      let id = "";
      await sendWords(keep, words, (once) => {
        id = once({ text }).send_id;
        atDispatch.push(kept);
        return end();
      }).catch((e: Error) => expect(e.message).toBe("offline"));
      // With the words before it leaves, or the app could close in between and send it again as a new one.
      expect(atDispatch.at(-1)).toMatchObject({ text, send_id: id, sending: "1" });
      return id;
    };
    const lost = () => Promise.reject(new Error("offline"));
    const first = await press("Shorter", lost);
    expect(first).toMatch(/^s_[0-9a-f]{24}$/);
    expect(await press("Shorter", lost)).toBe(first);
    const other = await press("Longer", async () => 1);
    expect(other).not.toBe(first);
    expect(kept).toEqual({});
    expect(await press("Longer", lost)).not.toBe(other);
  });
  it("makes the same words written again a new comment once the first has arrived", async () => {
    let kept: Words = { text: "Shorter" };
    const keep = keepWhileSending(
      () => kept,
      (w) => (kept = w),
      kept,
    );
    await sendWords(keep, kept, async (once) => {
      once({ text: "Shorter" });
      kept = { ...kept, text: "Longer", sending: undefined };
    });
    expect(kept.text).toBe("Longer");
    expect(lastTry(kept)).toEqual({});
  });
  it("keep a comment that was taken back, to send as a new one", async () => {
    let kept: Words = { text: "Shorter", failed: "1", send_id: "s_first", body: '{"text":"Shorter"}' };
    const send = sendWords(
      (w) => (kept = w),
      kept,
      async (once) => {
        expect(once({ text: "Shorter" }).send_id).toBe("s_first");
        return stillThere({ reply: "r1", taken_back: true });
      },
    );
    await expect(send).rejects.toThrow(answerWords.takenBack);
    expect(kept.text).toBe("Shorter");
    expect(kept.failed).toBeUndefined();
    expect(lastTry(kept)).toEqual({});
  });
  it("doesn't put back over newer words when its id is kept late", async () => {
    let kept: Words = { text: "sent" };
    const keep = keepWhileSending(
      () => kept,
      (w) => (kept = w),
      kept,
    );
    await sendWords(keep, kept, async (once) => {
      kept = { text: "next" };
      return once({ text: "sent" });
    });
    expect(kept).toEqual({ text: "next" });
  });
});

describe("words with files", () => {
  const files = JSON.stringify([
    { id: "1", name: "shot.png", size: 3, type: "image/png", ref: { sha256: "aa", name: "shot.png", size: 3, type: "image/png" } },
  ]);

  it("are something to lose without any text, and other words than the same without files", () => {
    expect(written({ files })).toBe(true);
    expect(holdsWords({ files })).toBe(true);
    expect(sameWords({ note: "Here" }, { note: "Here", files })).toBe(false);
    expect(sameWords({ note: "Here", files }, { note: "Here", files })).toBe(true);
  });
});

it("keeps an answer whose file never came up, when another device gave the same answer without it", () => {
  const files = JSON.stringify([{ id: "a", name: "plan.pdf", size: 4, type: "application/pdf" }]);
  const answered = view(["p1"], [question({ status: "answered" })], [answer({ choice: "Yes" })]);
  expect(unsentWords(answered, reader({ q: { choice: "Yes", files } }))).toMatchObject({ arrived: [], unsent: [{ key: "q" }] });
});

describe("words for a question somebody else answered first", () => {
  const mai = { id: "o_2", handle: "mai", name: "Mai", server: "" };
  const answered = question({ status: "answered" });

  const owner = { handle: "long", name: "Long" };
  const artifacts = JSON.stringify([{ id: "plan", title: "Plan" }]);
  it.each([{ choice: "Yes" }, { skipped: true }])("keeps words when the owner was first: %o", (reply) => {
    const v = view(["p1"], [answered], [answer(reply)]);
    expect(unsentWords(v, reader({ q: { choice: "Yes", artifacts } }), "p1", owner)).toMatchObject({
      arrived: [],
      unsent: [{ key: "q", why: expect.stringContaining("Long") }],
    });
  });
  it("holds the version for a draft when somebody else skipped it", () => {
    const v = view(["p1", "p2"], [answered], [answer({ skipped: true, author: mai })]);
    const read = reader({ q: { note: "still typing" } });
    expect(writingOn(v, "p1", read)).toBe(true);
    const byOwner = view(["p1", "p2"], [answered], [answer({ skipped: true })]);
    expect(writingOn(byOwner, "p1", read, owner)).toBe(true);
    expect(writingOn(byOwner, "p1", read)).toBe(false);
  });
  it("names the first writer even if the owner already corrected that answer", () => {
    const v = view(["p1"], [answered], [answer({ author: mai, choice: "Yes" }), answer({ correction: true, choice: "No" })]);
    expect(unsentWords(v, reader({ q: { choice: "Yes" } })).unsent[0]?.why).toBe(answerWords.unsent.answeredBy("Mai"));
  });
  it("does not take another person's correction for the owner's", () => {
    const v = view(["p1"], [answered], [answer({ choice: "Yes", author: mai, correction: true })]);
    expect(unsentWords(v, reader({ "q.again": { choice: "Yes", failed: "1" } })).arrived).toEqual([]);
  });
  it("checks the attached ids even on your own answer and names what didn't go", () => {
    const check = (ids: string[]) =>
      unsentWords(view(["p1"], [answered], [answer({ choice: "Yes", artifacts: ids })]), reader({ q: { choice: "Yes", artifacts } }));
    expect(check(["other"])).toMatchObject({ arrived: [], unsent: [{ text: expect.stringContaining("Plan") }] });
    expect(check(["plan"]).arrived).toEqual(["q"]);
  });
  it("keeps even a draft with only an artifact and a comment like somebody else's", () => {
    const v = view(["p1"], [answered], [answer({ author: mai, kind: "note", text: "same" })]);
    expect(unsentWords(v, reader({ q: { artifacts }, "p1.comment": { text: "same", failed: "1" } }))).toMatchObject({
      arrived: [],
      unsent: [{ text: expect.stringContaining("Plan") }],
    });
  });

  it("say who just answered, and keep the words to copy", () => {
    const v = view(["p1"], [answered], [answer({ choice: "Yes", author: mai })]);
    const { unsent, arrived } = unsentWords(v, reader({ q: { choice: "No", note: "not yet" } }), "p1");
    expect(unsent).toMatchObject([{ why: "Mai just answered. Your text is still here to copy.", text: "No\nnot yet" }]);
    expect(arrived).toEqual([]);
  });

  it("name the owner to who can edit, whose correction can't go", () => {
    const v = view(["p1"], [answered], [answer({ choice: "Yes" })]);
    const why = (key: string) => unsentWords(v, reader({ [key]: { note: "No" } }), "p1", { handle: "long", name: "Long" }).unsent[0]?.why;
    expect(why("q")).toBe("Long just answered. Your text is still here to copy.");
    expect(why(wordsKey.again("q"))).toBe("Long just answered. Your text is still here to copy.");
  });

  it("stay when that answer says the same, on your artifact and on somebody else's", () => {
    const words = reader({ q: { choice: "Yes" } });
    const theirs = view(["p1"], [answered], [answer({ choice: "Yes", author: mai })]);
    expect(unsentWords(theirs, words)).toMatchObject({ arrived: [], unsent: [{ key: "q" }] });
    const owners = view(["p1"], [answered], [answer({ choice: "Yes" })]);
    expect(unsentWords(owners, words, "p1", { handle: "long", name: "Long" })).toMatchObject({ arrived: [], unsent: [{ key: "q" }] });
  });

  it("stay when your own answer has other artifacts, and go when it has the same", () => {
    const artifacts = JSON.stringify([
      { id: "t_1", title: "Price list" },
      { id: "t_2", title: "" },
    ]);
    const words = reader({ q: { choice: "Yes", artifacts } });
    const with_ = (ids?: string[]) => unsentWords(view(["p1"], [answered], [answer({ choice: "Yes", artifacts: ids })]), words);
    expect(with_()).toMatchObject({ arrived: [], unsent: [{ text: "Yes\nArtifacts: Price list, Untitled" }] });
    expect(with_(["t_1"]).arrived).toEqual([]);
    expect(with_(["t_2", "t_1"])).toEqual({ arrived: ["q"], unsent: [] });
  });

  it("stay to copy when somebody else skipped it, and wait for Answer after all when you did", () => {
    const words = reader({ q: { note: "not yet" } });
    const skipped = (author?: ReplyView["author"]) => view(["p1"], [answered], [answer({ skipped: true, author })]);
    const long = { handle: "long", name: "Long" };
    expect(unsentWords(skipped(mai), words).unsent).toMatchObject([
      { why: "Mai just skipped this. Your text is still here to copy.", text: "not yet" },
    ]);
    expect(unsentWords(skipped(), words, "p1", long).unsent).toHaveLength(1);
    expect(unsentWords(skipped(), words).unsent).toEqual([]);
    expect(unsentWords(skipped({ ...mai, you: true }), words, "p1", long).unsent).toEqual([]);
    expect(writingOn(skipped(mai), "p1", words)).toBe(true);
    expect(writingOn(skipped(), "p1", words, long)).toBe(true);
    expect(writingOn(skipped(), "p1", words)).toBe(false);
  });

  it("say it as before when the answer is your own", () => {
    const v = view(["p1"], [answered], [answer({ choice: "Yes", author: { ...mai, you: true } })]);
    const { unsent } = unsentWords(v, reader({ q: { note: "No" } }), "p1", { handle: "long", name: "Long" });
    expect(unsent[0]?.why).toBe(answerWords.unsent.answered);
  });
});
