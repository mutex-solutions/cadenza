import { describe, expect, it } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { PostView, QuestionView, ReplyView, Spot, ThreadView } from "@cadenza/app-transport/api";
import { thread } from "@cadenza/app-transport/test/fakes";
import { unsentWords, wordsKey, writingOn, type Words } from "../artifact/unsent.ts";
import { answerSummary } from "../artifact/cards.ts";
import { askedOn, askedText, barOf, commentsElsewhere, shownIn, spotsOf, stepOpen, waitingElsewhere } from "./order.ts";
import {
  answerBody,
  arrivedSpots,
  canSend,
  changeWaiting,
  commentPart,
  commentsOf,
  dropComment,
  endSpotTry,
  keepComment,
  keepSpotDraft,
  onSpots,
  openProposals,
  queueAnswer,
  queueApprovals,
  queueRecommended,
  settleSpots,
  spotDraft,
  spotOnce,
  takeOut,
  undoableApprovals,
  undoApprovals,
  waitingAnswer,
  type WordsStore,
} from "./queue.ts";
import { sendQueue, settleSend, type SendQueue } from "./send.ts";
import {
  doneLine,
  elsewhereLine,
  namesOf,
  notSentLine,
  plainText,
  questionWords,
  recommendedNote,
  sendsLine,
  sentLine,
  tooMuchLine,
} from "./wording.ts";

const slots = (...names: string[]) => ({ slots: names.map((name) => ({ name, label: name.toUpperCase() })) });
const post = (id: string, seq: number) =>
  ({
    id,
    seq,
    title: id,
    attachments: [
      { index: 0, data: slots("goal", "rules") },
      { index: 1, file: { name: "a.png", sha256: "s", size: 1, type: "image/png" } },
    ],
  }) as unknown as PostView;
const q = (id: string, extra: Partial<QuestionView> = {}): QuestionView => ({
  id,
  post_id: "p1",
  text_html: id,
  waiting: false,
  status: "open",
  created_at: 1,
  ...extra,
});
const reply = (question: string, extra: Partial<ReplyView> = {}): ReplyView => ({
  id: `r_${question}`,
  kind: "answer",
  thread: "t1",
  post: "p1",
  question,
  delivered: false,
  created_at: 1,
  ...extra,
});
const view = (questions: QuestionView[], replies: ReplyView[] = [], posts = [post("p1", 1)]): ThreadView => ({
  thread: thread("t1"),
  posts,
  questions,
  replies,
});

function store(initial: Record<string, Words> = {}): WordsStore & { all: Map<string, Words> } {
  const all = new Map(Object.entries(initial));
  return {
    all,
    read: (key) => all.get(key) ?? {},
    keep: (key, words) => void (Object.values(words).some(Boolean) ? all.set(key, words) : all.delete(key)),
  };
}
const ids = (list: readonly { q: QuestionView }[]) => list.map((a) => a.q.id);
const asked = (questions: QuestionView[], s = store(), replies: ReplyView[] = []) => askedOn(view(questions, replies), "p1", s.read);

describe("the questions of a version", () => {
  it("come from top to bottom: the top, after each block, after the whole attachment, after the file", () => {
    const list = asked([
      q("file", { n: 1, at: { attachment: 1 } }),
      q("whole", { n: 2, at: { attachment: 0 } }),
      q("rules2", { n: 4, at: { attachment: 0, block: "rules" } }),
      q("rules1", { n: 3, at: { attachment: 0, block: "rules" } }),
      q("top", { n: 5 }),
      q("goal", { n: 6, at: { attachment: 0, block: "goal" } }),
    ]);
    expect(ids(list)).toEqual(["top", "goal", "rules1", "rules2", "whole", "file"]);
    expect(spotsOf(list).map((s) => ids(s.items))).toEqual([["top"], ["goal"], ["rules1", "rules2"], ["whole"], ["file"]]);
  });

  it("go to the top when their part isn't in the version, or isn't on screen", () => {
    const list = [q("a", { at: { attachment: 0, block: "gone" } }), q("b", { at: { attachment: 7 } }), q("c", { at: { attachment: 1 } })];
    expect(asked(list).map((a) => a.at)).toEqual([undefined, undefined, { attachment: 1 }]);
    expect(askedOn(view(list), "p1", store().read, () => false).every((a) => !a.at)).toBe(true);
  });

  it("without a number come last, the one an agent is blocked on first", () => {
    expect(ids(asked([q("late", { created_at: 9 }), q("blocked", { waiting: true, created_at: 10 }), q("set", { n: 1 })]))).toEqual([
      "set",
      "blocked",
      "late",
    ]);
  });

  it("say what became of each, and leave out reviews, other versions and what was dismissed or replaced", () => {
    const s = store({ q2: { choice: "A", queued: "1" } });
    const list = asked(
      [
        q("q1"),
        q("q2"),
        q("q3", { status: "answered" }),
        q("q4", { status: "answered" }),
        q("q5", { status: "withdrawn" }),
        q("no1", { status: "dismissed" }),
        q("no2", { status: "replaced" }),
        q("no3", { review: true }),
        q("no4", { post_id: "p0" }),
      ],
      s,
      [reply("q3", { choice: "A" }), reply("q4", { skipped: true })],
    );
    expect(list.map((a) => [a.q.id, a.state])).toEqual([
      ["q1", "open"],
      ["q2", "waiting"],
      ["q3", "answered"],
      ["q4", "skipped"],
      ["q5", "withdrawn"],
    ]);
  });
});

describe("the bar", () => {
  const s = store({ b: { choice: "A", queued: "1" } });
  const four = [q("a", { n: 1 }), q("b", { n: 2 }), q("c", { n: 3, status: "answered" }), q("d", { n: 4 })];

  it("says where you are, how many have no answer yet and how many wait", () => {
    expect(barOf(asked(four, s), "d", 2)).toEqual({ show: true, steps: true, position: "4 of 4", left: "2 left", open: 2, waiting: 3 });
  });

  it("goes to the next one still to answer, both ways and round the end", () => {
    const list = asked(four, s);
    expect(stepOpen(list, "a", 1)).toBe("d");
    expect(stepOpen(list, "d", 1)).toBe("a");
    expect(stepOpen(list, "a", -1)).toBe("d");
    expect(stepOpen(list, undefined, 1)).toBe("a");
    expect(stepOpen(list, undefined, -1)).toBe("d");
    expect(stepOpen(asked([q("c", { status: "answered" })]), "c", 1)).toBeUndefined();
  });

  it("isn't there for one question at the top, nor once everything is answered", () => {
    expect(barOf(asked([q("a")]), "a").show).toBe(false);
    expect(barOf(asked([q("a", { at: { attachment: 1 } })]), "a").show).toBe(true);
    expect(barOf(asked([q("a", { status: "answered" }), q("b", { status: "answered" })]), "a")).toMatchObject({
      show: false,
      steps: true,
      left: "All answered",
    });
  });

  it("does not call a skipped question answered", () => {
    const list = askedOn(
      view([q("a", { status: "answered" }), q("b", { status: "answered" })], [reply("b", { skipped: true })]),
      "p1",
      store({}).read,
    );
    expect(barOf(list, "b").left).toBe("No questions left");
  });

  it("stays while something waits, and doesn't count what the agent took back", () => {
    expect(barOf(asked([q("b"), q("w", { status: "withdrawn" })], s), "b")).toMatchObject({ show: true, position: "1 of 1", left: "" });
    expect(barOf([], undefined, 1).show).toBe(true);
    const back = { status: "withdrawn" as const };
    expect(barOf(asked([q("v", back), q("w", back)]), "w")).toMatchObject({ show: false, left: "No questions left" });
    expect(barOf(asked([q("v", back), q("a", { status: "answered" })]), "a").left).toBe("All answered");
  });

  it("leads on from a question that was taken back while you were at it", () => {
    const list = asked([q("w", { status: "withdrawn" }), q("b")]);
    expect(barOf(list, "w")).toMatchObject({ show: true, position: "", left: "1 left" });
    expect(stepOpen(list, "w", 1)).toBe("b");
  });

  it("shows one question per place: yours, else the first open, else one that waits", () => {
    const list = asked(four, s);
    expect(shownIn(list, "c")?.q.id).toBe("c");
    expect(shownIn(list, undefined)?.q.id).toBe("a");
    expect(shownIn(list.slice(1, 3), undefined)?.q.id).toBe("b");
    expect(shownIn(list.slice(2, 3), undefined)).toBeUndefined();
  });
});

describe("a question about a whole page", () => {
  const paged = post("p1", 1);
  const data = {
    ...slots("goal", "rules", "checks"),
    pages: [
      { id: "plan", slots: ["goal", "rules"] },
      { id: "after", slots: ["checks"] },
    ],
  };
  paged.attachments = [{ index: 0, data }] as unknown as PostView["attachments"];
  const on = (list: QuestionView[]) => askedOn(view(list, [], [paged]), "p1", store().read);

  it("comes before the first part, apart from questions on that part", () => {
    const list = on([
      q("b", { at: { attachment: 0, page: "after" } }),
      q("c", { n: 1, at: { attachment: 0, page: "plan", block: "goal" } }),
      q("a", { at: { attachment: 0, page: "plan" } }),
    ]);
    expect(list.map((a) => [a.q.id, a.at])).toEqual([
      ["a", { attachment: 0, block: "goal", page: "plan" }],
      ["c", { attachment: 0, block: "goal" }],
      ["b", { attachment: 0, block: "checks", page: "after" }],
    ]);
    expect(spotsOf(list)).toHaveLength(3);
    expect(stepOpen(list, "c", 1)).toBe("b");
    expect(stepOpen(list, "b", 1)).toBe("a");
  });

  it("counts skipped and queued but not withdrawn questions here, and only open ones left", () => {
    const at = { attachment: 0, block: "goal" };
    const s = store({ b: { choice: "A", queued: "1" } });
    const list = askedOn(
      view(
        [
          q("a", { at, status: "answered" }),
          q("b", { at }),
          q("c", { at, status: "withdrawn" }),
          q("d", { at: { attachment: 0, page: "after" } }),
        ],
        [reply("a", { skipped: true })],
        [paged],
      ),
      "p1",
      s.read,
    );
    expect(barOf(list, "d", 0, "plan")).toMatchObject({ position: "2 questions here · 0 left", left: "1 left overall", waiting: 1 });
    expect(barOf(list, "a", 0, "after")).toMatchObject({ position: "1 question here · 1 left", left: "" });
    expect(barOf(list, "d", 0, "empty")).toMatchObject({ position: "None here · 1 left overall", left: "" });
  });

  it("goes to the top when that page isn't in the version", () => {
    expect(on([q("a", { at: { attachment: 0, page: "gone" } })]).map((a) => a.at)).toEqual([undefined]);
  });
});

describe("the queue", () => {
  const proposal = q("p", { proposal_html: "<p>Sync</p>" });

  it("takes an answer that says something; a proposal needs a decision and a change its wording", () => {
    expect(canSend(q("a"), {})).toBe(false);
    expect(canSend(q("a"), { note: "  " })).toBe(false);
    expect(canSend(q("a"), { note: "mine" })).toBe(true);
    expect(canSend(proposal, { note: "hm" })).toBe(false);
    expect(canSend(proposal, { decision: "reject" })).toBe(true);
    expect(canSend(proposal, { decision: "change" })).toBe(false);
    expect(answerBody(proposal, { decision: "change", note: " Call it Sync " })).toEqual({ decision: "change", text: "Call it Sync" });
    expect(answerBody(q("a"), { decision: "approve", choice: "A" })).toEqual({ choice: "A" });
  });

  it("gives an answer back to change it, and taking it out drops the pick but not your words", () => {
    const s = store();
    queueAnswer(s, q("a"), { choice: "A", note: "why" });
    expect(asked([q("a")], s)[0]?.state).toBe("waiting");
    changeWaiting(s, q("a"));
    expect(s.read("a")).toMatchObject({ choice: "A", note: "why" });
    expect(asked([q("a")], s)[0]?.state).toBe("open");
    takeOut(s, q("a"));
    expect(s.read("a")).toEqual({ note: "why" });
  });

  it("takes no answer with an artifact, which it can't send, and leaves the words", () => {
    const artifacts = '[{"id":"t_1","title":"Price list"}]';
    const s = store({ a: { choice: "A", artifacts } });
    expect(() => queueAnswer(s, q("a"), s.read("a"))).toThrow(/can't be queued/);
    expect(() => queueAnswer(s, q("a"), { choice: "A" })).toThrow(/can't be queued/);
    expect(s.read("a")).toEqual({ choice: "A", artifacts });
  });

  it("says in one line what waits", () => {
    expect(waitingAnswer(q("a"), { choice: "Fixed", note: "until Monday" })).toBe("Fixed · “until Monday”");
    expect(waitingAnswer(proposal, { decision: "change", note: "Sync" })).toBe("Change · “Sync”");
  });

  it.each(["recommended", "approvals", "direct"])("keeps attached artifacts out of %s queues", (how) => {
    const draft = { artifacts: JSON.stringify([{ id: "plan", title: "Plan" }]) };
    const s = store({ a: draft });
    const item = q("a", how === "approvals" ? { proposal_html: "Plan" } : { choices: ["A"], recommend: "A" });
    const list = asked([item], s);
    if (how === "direct") expect(() => queueAnswer(s, item, { ...draft, choice: "A" })).toThrow(/can't be queued/);
    else if (how === "recommended") expect(queueRecommended(s, list)).toBe(0);
    else expect(queueApprovals(s, list)).toEqual([]);
    expect(s.read("a")).toEqual(draft);
    expect(asked([item], s)[0]?.state).toBe("open");
  });

  it("fills the recommended answer only where you said nothing, and never approves a proposal", () => {
    const attached = { artifacts: '[{"id":"t_1","title":"Price list"}]' };
    const s = store({ mine: { choice: "B" }, typed: { note: "well" }, attached });
    const pick = { choices: ["A", "B"], recommend: "A" };
    const list = [q("x", pick), q("mine", pick), q("typed", pick), q("attached", pick), q("none"), q("odd", { ...pick, recommend: "Z" })];
    expect(queueRecommended(s, asked([...list, { ...proposal, recommend: "A", choices: ["A"] }], s))).toBe(1);
    expect(s.read("x")).toMatchObject({ choice: "A", queued: "1" });
    expect(s.read("mine")).toEqual({ choice: "B" });
    expect(s.read("attached")).toEqual(attached);
    expect(s.read("p")).toEqual({});
  });

  describe("approving the open proposals", () => {
    const p = (id: string, extra: Partial<QuestionView> = {}) => q(id, { proposal_html: `<p>${id}</p>`, ...extra });

    it("queues Approve only for open proposals you said nothing about", () => {
      const said: Record<string, Words> = {
        rejected: { decision: "reject" },
        queuedNo: { decision: "reject", queued: "1" },
        changed: { decision: "change", note: "Sync" },
        noted: { note: "hm" },
        reasoned: { why: "too long" },
        going: { sending: "1" },
        attached: { artifacts: '[{"id":"t_1","title":"Price list"}]' },
      };
      const s = store({ ...said, routed: { to: "s_2" } });
      const list = asked(
        [
          p("a"),
          p("routed"),
          ...Object.keys(said).map((id) => p(id)),
          p("answered", { status: "answered" }),
          p("skipped", { status: "answered" }),
          p("gone", { status: "withdrawn" }),
          p("review", { review: true }),
          p("older", { post_id: "p0" }),
          q("plain", { choices: ["A"], recommend: "A" }),
        ],
        s,
        [reply("skipped", { skipped: true })],
      );
      expect(ids(openProposals(list, s.read)).sort()).toEqual(["a", "routed"]);
      expect(queueApprovals(s, list).sort()).toEqual(["a", "routed"]);
      expect(s.read("a")).toMatchObject({ decision: "approve", queued: "1" });
      expect(s.read("routed")).toMatchObject({ decision: "approve", queued: "1", to: "s_2" });
      for (const [id, words] of Object.entries(said)) expect(s.read(id)).toEqual(words);
      expect([...s.all.keys()].sort()).toEqual(["a", "routed", ...Object.keys(said)].sort());
    });

    it("leaves alone what you answered after the list was drawn, and a proposal it didn't show", () => {
      const s = store();
      const drawn = asked([p("a"), p("b")], s);
      s.keep("b", { decision: "reject", queued: "1" });
      expect(queueApprovals(s, drawn)).toEqual(["a"]);
      expect(s.read("b").decision).toBe("reject");
    });

    it("undoes only its own approvals that still wait as they were", () => {
      const s = store({ own: { decision: "approve", queued: "1" }, a: { to: "s_2" } });
      const all = [p("own"), p("a"), p("b"), p("c"), p("d"), p("e")];
      const made = queueApprovals(s, asked(all, s));
      s.keep("b", { ...s.read("b"), note: "but shorter" });
      s.keep("c", { decision: "reject", queued: "1" });
      s.keep("d", { ...s.read("d"), sending: "1" });
      const now = asked([...all.slice(0, 5), p("e", { status: "withdrawn" })], s);
      expect(ids(undoableApprovals(now, made, s.read))).toEqual(["a"]);
      undoApprovals(s, now, made);
      expect(s.read("a")).toEqual({ to: "s_2" });
      expect(s.read("own").queued).toBe("1");
      expect(s.read("b")).toMatchObject({ decision: "approve", note: "but shorter", queued: "1" });
      expect(s.read("c").decision).toBe("reject");
      expect(s.read("d").sending).toBe("1");
    });
  });

  it("collects comments on a version, which can be changed and dropped", () => {
    const s = store();
    keepComment(s, "p1", { text: " Too long ", part: "0:goal" });
    keepComment(s, "p1", { text: "Fine" });
    const [first, second] = commentsOf(s.read, "p1");
    expect(first).toMatchObject({ text: "Too long", part: "0:goal" });
    keepComment(s, "p1", { ...first!, text: "Shorter" });
    dropComment(s, "p1", second!.id);
    expect(commentsOf(s.read, "p1").map((c) => c.text)).toEqual(["Shorter"]);
    expect(writingOn(view([]), "p1", s.read)).toBe(true);
    dropComment(s, "p1", first!.id);
    expect(s.all.size).toBe(0);
  });

  it("forgets a half changed comment when the comment is taken out, and no other", () => {
    const s = store();
    keepComment(s, "p1", { text: "Too long" });
    keepComment(s, "p1", { text: "Fine" });
    const [first, second] = commentsOf(s.read, "p1");
    s.keep(`${first!.id}.edit`, { text: "Too long by half" });
    s.keep(`${second!.id}.edit`, { text: "Fine, thanks" });
    keepComment(s, "p1", { ...first!, text: "Shorter" });
    expect(s.read(`${first!.id}.edit`).text).toBe("Too long by half");
    dropComment(s, "p1", first!.id);
    expect(s.read(`${first!.id}.edit`)).toEqual({});
    expect(s.read(`${second!.id}.edit`).text).toBe("Fine, thanks");
  });

  it("sends a comment on a part under one id until it says something else", () => {
    const s = store();
    const spot = { attachment: 0, block: "goal" };
    keepSpotDraft(s, "p1", spot, "Shorter");
    const id = (text: string) => spotOnce(s, "p1", spot, { text }).send_id;
    const first = id("Shorter");
    expect(id("Shorter")).toBe(first);
    keepSpotDraft(s, "p1", spot, "Shorter!");
    keepSpotDraft(s, "p1", spot, "Shorter");
    keepSpotDraft(s, "p1", { attachment: 1 }, "On the picture");
    expect(id("Shorter")).toBe(first);
    expect(id("Longer")).not.toBe(first);
    const last = id("Longer");
    keepSpotDraft(s, "p1", spot, "");
    keepSpotDraft(s, "p1", spot, "Longer");
    expect(id("Longer")).not.toBe(last);
  });

  it("keeps the words begun on each picture of a gallery or comparison apart", () => {
    const s = store();
    const on = (quote: string, more = {}) => ({ attachment: 0, block: "shots", quote, ...more });
    keepSpotDraft(s, "p1", on("Image 1: Before", { x: 0.1, y: 0.2 }), "Too dark");
    keepSpotDraft(s, "p1", on("Image 2"), "Too wide");
    keepSpotDraft(s, "p1", on("After"), "Better");
    const read = (spot: Spot) => spotDraft(s.read, "p1", spot);
    // Another point of the same picture is the same comment, moved.
    expect(read(on("Image 1: Before", { x: 0.9, y: 0.9 }))).toBe("Too dark");
    expect([read(on("Image 2: new caption")), read(on("After")), read(on("Before"))]).toEqual(["Too wide", "Better", ""]);
    expect(read({ attachment: 0, block: "shots" })).toBe("");
  });

  it("still finds the words an earlier version of the app kept for a part, and keeps them once", () => {
    const s = store();
    s.keep("p1.spots", { list: JSON.stringify([{ id: "0:shots", text: "Half a thought" }]) });
    const spot = { attachment: 0, block: "shots", quote: "Image 2" };
    expect(spotDraft(s.read, "p1", spot)).toBe("Half a thought");
    keepSpotDraft(s, "p1", spot, "A whole thought");
    expect(spotDraft(s.read, "p1", { ...spot, quote: "Image 1" })).toBe("");
    keepSpotDraft(s, "p1", spot, "");
    expect(s.read("p1.spots")).toEqual({});
  });

  it("gives the words begun on a part a key of their own, with their last try", () => {
    const s = store();
    const words = onSpots(s);
    const key = wordsKey.spot("p1", { attachment: 1 });
    words.keep(key, { text: "Too dark", send_id: "s_1", body: "{}", sending: "1" });
    // On its way, nobody knows whether it arrives.
    expect(words.read(key)).toEqual({ text: "Too dark", send_id: "s_1", body: "{}", failed: "1" });
    expect(spotDraft(s.read, "p1", { attachment: 1 })).toBe("Too dark");
    words.keep("p1.comment", { text: "About all of it" });
    expect([s.read("p1.comment").text, words.read("p1.comment").text]).toEqual(["About all of it", "About all of it"]);
    words.keep(key, {});
    expect([words.read(key), s.read("p1.spots")]).toEqual([{}, {}]);
  });

  it("drops the words begun on a part once the server has them, and nothing else", () => {
    const s = store();
    const [goal, rules] = ["goal", "rules"].map((block) => ({ attachment: 0, block })) as [Spot, Spot];
    keepSpotDraft(s, "p1", goal, " Shorter ");
    keepSpotDraft(s, "p1", rules, "Shorter");
    const { send_id } = spotOnce(s, "p1", goal, { text: "Shorter" });
    // The same words from before, on the same part, prove nothing.
    settleSpots(view([], [reply("", { kind: "comment", text: "Shorter", spot: goal })]), s);
    expect(spotDraft(s.read, "p1", goal)).toBe(" Shorter ");
    const there = view([], [reply("", { kind: "comment", text: "Shorter", spot: goal, send_id })]);
    keepSpotDraft(s, "p1", goal, "Longer");
    settleSpots(there, s);
    expect(spotDraft(s.read, "p1", goal)).toBe("Longer");
    keepSpotDraft(s, "p1", goal, "Shorter");
    expect(arrivedSpots(there, s.read)).toEqual(["p1"]);
    settleSpots(there, s);
    expect(spotDraft(s.read, "p1", goal)).toBe("");
    expect(spotDraft(s.read, "p1", rules)).toBe("Shorter");
    expect(arrivedSpots(there, s.read)).toEqual([]);
  });

  it("ends the try of a comment on a part: sent words go, newer ones and taken back ones stay for a new comment", () => {
    const s = store();
    const spot = { attachment: 0, block: "goal" };
    const send = (text: string) => {
      keepSpotDraft(s, "p1", spot, text);
      return spotOnce(s, "p1", spot, { text }).send_id;
    };
    endSpotTry(s, "p1", spot, send("A"), "A");
    expect(spotDraft(s.read, "p1", spot)).toBe("");
    const first = send("A");
    keepSpotDraft(s, "p1", spot, "B");
    endSpotTry(s, "p1", spot, first, "A");
    expect(spotDraft(s.read, "p1", spot)).toBe("B");
    const second = send("A");
    expect(second).not.toBe(first);
    endSpotTry(s, "p1", spot, second);
    expect(spotDraft(s.read, "p1", spot)).toBe("A");
    expect(send("A")).not.toBe(second);
  });

  it("keeps the words begun on each part apart, holds the version for them, and points back to it", () => {
    const s = store();
    const read = (key: string) => s.read(key);
    keepSpotDraft(s, "p1", { attachment: 0, block: "goal" }, "Shorter");
    keepSpotDraft(s, "p1", { attachment: 0, block: "rules" }, "Which ones?");
    keepSpotDraft(s, "p1", { attachment: 0, block: "goal" }, "Much shorter ");
    expect(spotDraft(read, "p1", { attachment: 0, block: "goal", quote: "x" })).toBe("Much shorter ");
    expect(spotDraft(read, "p1", { attachment: 0, block: "rules" })).toBe("Which ones?");
    expect(spotDraft(read, "p1", { attachment: 1 })).toBe("");
    const two = view([], [], [post("p1", 1), post("p2", 2)]);
    expect(writingOn(two, "p1", read)).toBe(true);
    expect(commentsElsewhere(two, "p2", read).map((p) => p.id)).toEqual(["p1"]);
    expect(commentsElsewhere(two, "p1", read)).toEqual([]);
    keepSpotDraft(s, "p1", { attachment: 0, block: "goal" }, " ");
    keepSpotDraft(s, "p1", { attachment: 0, block: "rules" }, "");
    expect(s.all.size).toBe(0);
    expect(commentsElsewhere(two, "p2", read)).toEqual([]);
  });

  it("survives a list it can't read", () => {
    expect(commentsOf(() => ({ list: "{" }), "p1")).toEqual([]);
    expect(commentsOf(() => ({ list: '[1,{"id":"a"},{"id":"b","text":"ok"}]' }), "p1")).toEqual([{ id: "b", text: "ok" }]);
  });
});

describe("sending the queue", () => {
  type Sent = { send_id: string } & Record<string, unknown>;
  function sender(s: WordsStore, answer: (body: Sent, n: number) => unknown, now: () => ThreadView = () => view([])) {
    const bodies: Sent[] = [];
    let reads = 0;
    const o: Omit<SendQueue, "view"> = {
      store: s,
      postId: "p1",
      refresh: async () => (reads++, now()),
      client: {
        call: (async (_: string, init: { body: Sent }) => {
          bodies.push(init.body);
          return answer(init.body, bodies.length);
        }) as never,
      },
    };
    return { bodies, reads: () => reads, send: (v: ThreadView, extra: Partial<SendQueue> = {}) => sendQueue({ ...o, view: v, ...extra }) };
  }
  const ok = (n: number, open = 0) => ({ send_id: "x", replies: Array.from({ length: n }, () => ({ reply: "r" })), open, replayed: false });
  const failure = (status: number) => Object.assign(new Error("no"), { status });
  const open = view([q("a"), q("b"), q("c", { proposal_html: "x" }), q("r", { review: true })]);
  const filled = () => {
    const s = store();
    queueAnswer(s, q("a"), { choice: "A" });
    queueAnswer(s, q("c", { proposal_html: "x" }), { decision: "reject", note: "no" });
    keepComment(s, "p1", { text: "Too long", part: "0:rules" });
    keepComment(s, "p1", { text: "General" });
    return s;
  };

  it("sends answers, comments and your decision in one call and clears only those", async () => {
    const s = filled();
    s.keep("b", { note: "still writing" });
    s.keep(wordsKey.changes("r"), { text: "See comments" });
    const w = sender(s, () => ok(5, 1));
    const out = await w.send(open, { review: { questionId: "r", verdict: "request_changes", text: "See comments" } });
    expect(out).toEqual({ sent: 5, open: 1, to: [] });
    expect(w.bodies[0]).toEqual({
      send_id: expect.stringMatching(/^[A-Za-z0-9_-]{8,64}$/),
      answers: [
        { question_id: "a", choice: "A" },
        { question_id: "c", decision: "reject", note: "no" },
      ],
      comments: [
        { post_id: "p1", kind: "comment", text: "Too long", spot: { attachment: 0, block: "rules" }, send_id: expect.any(String) },
        { post_id: "p1", kind: "note", text: "General", send_id: expect.any(String) },
      ],
      review: { question_id: "r", verdict: "request_changes", text: "See comments", post_id: "p1" },
    });
    expect([...s.all]).toEqual([["b", { note: "still writing" }]]);
  });

  it("names the session each goes to, and says who got them", async () => {
    const s = filled();
    keepComment(s, "p1", { text: "For Codex", to: "s_codex" });
    const [claude, codex] = [
      { session_id: "s_claude", agent: "claude-code" },
      { session_id: "s_codex", agent: "codex" },
    ];
    const w = sender(s, () => ({ ...ok(0), replies: [claude, codex, claude].map((to) => ({ reply: "r", to })) }));
    const out = await w.send(open, {
      sessionFor: { answer: (x) => (x.id === "a" ? "s_claude" : undefined), comment: (c) => c.to },
      review: { questionId: "r", verdict: "approve", session_id: "s_codex" },
    });
    expect(w.bodies[0]).toMatchObject({
      answers: [{ question_id: "a", choice: "A", session_id: "s_claude" }, { question_id: "c" }],
      comments: [{ text: "Too long" }, { text: "General" }, { text: "For Codex", session_id: "s_codex" }],
      review: { question_id: "r", verdict: "approve", session_id: "s_codex" },
    });
    expect((w.bodies[0]?.answers as object[])[1]).not.toHaveProperty("session_id");
    expect(out?.to).toEqual([claude, codex]);
    // The session is no part of what you said: the queue is clear.
    expect(s.all.size).toBe(0);
  });

  it("uses the same id again when the connection dropped, and a new one after the server refused", async () => {
    const s = filled();
    const w = sender(s, (_, n) => {
      if (n === 1) throw failure(0);
      if (n === 2) throw failure(409);
      return ok(4);
    });
    await expect(w.send(open)).rejects.toThrow();
    expect(s.read("a")).toMatchObject({ choice: "A", queued: "1" });
    expect(s.read("a").sending).toBeFalsy();
    await expect(w.send(open)).rejects.toThrow();
    expect(w.reads()).toBe(1);
    await w.send(open);
    const [one, two, three] = w.bodies.map((b) => b.send_id);
    expect(two).toBe(one);
    expect(three).not.toBe(two);
    expect(s.all.size).toBe(0);
  });

  it("sends only what waited when you pressed, as it was then, however long the send waits its turn", async () => {
    const s = filled();
    keepComment(s, "p1", { id: "c1", text: "First wording" });
    const w = sender(s, () => ok(3));
    let start = () => {};
    const turn = new Promise<void>((done) => (start = done));
    const out = w.send(open, { alone: (_, run) => turn.then(run) });
    // Meanwhile you answer another one, change what waits, and write one more comment.
    queueAnswer(s, q("b"), { note: "late" });
    queueAnswer(s, q("c", { proposal_html: "x" }), { decision: "approve" });
    keepComment(s, "p1", { id: "c1", text: "Second wording" });
    keepComment(s, "p1", { text: "One more" });
    start();
    await out;
    expect(w.bodies).toMatchObject([
      { answers: [{ question_id: "a", choice: "A" }], comments: [{ text: "Too long" }, { text: "General" }] },
    ]);
    expect(w.bodies[0]?.answers).toHaveLength(1);
    expect([s.read("b"), s.read("c")]).toMatchObject([
      { note: "late", queued: "1" },
      { decision: "approve", queued: "1" },
    ]);
    expect(commentsOf(s.read, "p1").map((c) => c.text)).toEqual(["Second wording", "One more"]);
  });

  it("leaves out a question the agent took back after a lost send, and sends the rest at the first press", async () => {
    const s = filled();
    const now = view([q("a", { status: "withdrawn" }), q("b"), q("c", { proposal_html: "x" }), q("r", { review: true })]);
    const w = sender(
      s,
      (body, n) => {
        if (n === 1) throw failure(0);
        if ((body.answers as { question_id: string }[]).some((a) => a.question_id === "a")) throw failure(409);
        return ok(3);
      },
      () => now,
    );
    await expect(w.send(open)).rejects.toThrow();
    await w.send(now);
    expect(w.bodies[1]).toMatchObject({ answers: [{ question_id: "c", decision: "reject" }] });
    expect(w.bodies[1]?.send_id).not.toBe(w.bodies[0]?.send_id);
  });

  const delivered = (send_id: string) => [
    reply("margin", { send_id, kind: "comment", question: undefined, text: "Too long" }),
    reply("general", { send_id, kind: "note", question: undefined, text: "General" }),
    reply("a", { send_id, choice: "A" }),
    reply("c", { send_id, decision: "reject", text: "no" }),
  ];

  it("finds out what arrived before sending a queue that changed after a lost answer", async () => {
    const s = filled();
    let id = "";
    const w = sender(
      s,
      (body, n) => {
        id ||= body.send_id;
        if (n === 1) throw failure(0);
        return ok(1);
      },
      () => view([q("a", { status: "answered" }), q("b"), q("c", { status: "answered" })], delivered(id)),
    );
    await expect(w.send(open)).rejects.toThrow();
    queueAnswer(s, q("b"), { note: "late" });
    await w.send(open);
    expect(w.bodies[1]).toEqual({ send_id: expect.not.stringMatching(id), answers: [{ question_id: "b", text: "late" }] });
    expect(s.all.size).toBe(0);
  });

  it("doesn't send a changed queue while nobody knows if the first arrived", async () => {
    const s = filled();
    const w = sender(
      s,
      () => {
        throw failure(0);
      },
      () => {
        throw failure(0);
      },
    );
    await expect(w.send(open)).rejects.toThrow();
    queueAnswer(s, q("b"), { note: "late" });
    await expect(w.send(open)).rejects.toThrow();
    expect(w.bodies).toHaveLength(1);
  });

  it("clears a send that arrived after all, but keeps what you changed since", async () => {
    const s = filled();
    const w = sender(s, () => {
      throw failure(500);
    });
    await expect(w.send(open)).rejects.toThrow();
    const id = s.read(wordsKey.send("t1")).send_id!;
    const general = commentsOf(s.read, "p1")[1]!;
    keepComment(s, "p1", { ...general, text: "General, twice" });
    changeWaiting(s, q("a"));
    s.keep("a", { choice: "B" });
    const after = view([q("a", { status: "answered" }), q("c", { status: "answered" })], delivered(id));
    expect(settleSend(view([]), s)).toBe(false);
    expect(settleSend(after, s)).toBe(true);
    expect(commentsOf(s.read, "p1").map((c) => c.text)).toEqual(["General, twice"]);
    expect(unsentWords(after, s.read, "p1").unsent.map((u) => u.text)).toEqual(["B"]);
    expect(settleSend(after, s)).toBe(false);
  });

  it("sends the exact spot of a comment, and keeps the comment when the spot changed since", async () => {
    const s = store();
    const line = { attachment: 0, block: "rules", line: 12, side: "new" };
    keepComment(s, "p1", { text: "Why?", part: "0:rules", spot: line });
    const [kept] = commentsOf(s.read, "p1");
    expect(commentPart(kept!, post("p1", 1))).toBe("line 12 of RULES");
    expect(commentPart({ id: "x", text: "", part: "0:goal" }, post("p1", 1))).toBe("GOAL");
    const w = sender(s, () => {
      keepComment(s, "p1", { ...kept!, spot: { ...line, line: 13 } });
      return ok(1);
    });
    await w.send(open);
    expect(w.bodies[0]?.comments).toEqual([{ post_id: "p1", send_id: kept!.id, kind: "comment", text: "Why?", spot: line }]);
    expect(commentsOf(s.read, "p1").map((c) => c.spot?.line)).toEqual([13]);
  });

  it("does nothing with an empty queue", async () => {
    const w = sender(store(), () => ok(0));
    expect(await w.send(open)).toBeUndefined();
    expect(w.bodies).toEqual([]);
  });

  it("sends the new wording of a change and the reason for it apart, and knows both when they arrived", () => {
    const p = q("c", { proposal_html: "x" });
    const words = { decision: "change", note: " Call it Sync ", why: "Shorter" };
    expect(answerBody(p, words)).toEqual({ decision: "change", text: "Call it Sync", note: "Shorter" });
    expect(answerBody(p, { ...words, decision: "approve" })).toEqual({ decision: "approve", note: "Call it Sync" });
    expect(waitingAnswer(p, words)).toBe("Change · “Call it Sync” · “Shorter”");
    const s = store();
    s.keep("c", words);
    const done = (note: string) => view([q("c", { status: "answered" })], [reply("c", { decision: "change", text: "Call it Sync", note })]);
    expect(unsentWords(done("Shorter"), s.read, "p1").arrived).toEqual(["c"]);
    expect(unsentWords(done("Other"), s.read, "p1").unsent[0]?.text).toBe("Change\nCall it Sync\nShorter");
    takeOut(s, p);
    expect(s.read("c")).toEqual({ note: " Call it Sync ", why: "Shorter" });
  });

  it("says how much to take out when a decision can't take everything along", () => {
    expect(tooMuchLine(200, 100)).toBe("");
    expect(tooMuchLine(201, 103)).toBe("Too much to send at once. Remove 1 answer and 3 comments first");
  });

  it("shows an answer that lost against the agent as not sent, with its decision", () => {
    const s = store();
    queueAnswer(s, q("c", { proposal_html: "x" }), { decision: "change", note: "Call it Sync" });
    const gone = view([q("c", { status: "withdrawn" })]);
    expect(unsentWords(gone, s.read, "p1").unsent.map((u) => [u.text, u.why])).toEqual([
      ["Change\nCall it Sync", "The agent took this question back before you sent this. Your text is still here to copy."],
    ]);
  });
});

describe("the words", () => {
  it("name everyone who got something, and only one agent by its short name", () => {
    const at = (agent: string, machine: string) => ({ session_id: machine, agent, machine });
    expect(namesOf([], "Claude Code")).toBe("Claude Code");
    expect(namesOf([at("codex", "vm-03")], "Claude Code")).toBe("Codex");
    expect(namesOf([at("codex", "vm-03"), at("claude-code", "laptop"), { session_id: "x" }], "Claude Code")).toBe(
      "Codex on vm-03, Claude Code on laptop and another agent",
    );
  });
  it("count what is sent and what is left", () => {
    expect(sentLine("Codex", 3)).toBe("Sent to Codex · 3 still open");
    expect(sentLine("Codex", 0)).toBe("Sent to Codex");
    expect(sendsLine(0, 4)).toBe("Sends 4 comments");
    expect(sendsLine(1, 1)).toBe("Sends 1 answer and 1 comment");
    expect(sendsLine(0, 0)).toBe("");
    expect(doneLine(12, 4)).toBe("12 answered · 4 withdrawn");
    expect(doneLine(4, 0)).toBe("4 answered");
    expect(recommendedNote("Safer.")).toBe("Recommended · Safer.");
  });

  it("say when a send may have arrived, and that the answers are kept either way", () => {
    const offline = (more: { neverSent?: boolean; reason?: string } = {}) => new ApiError("offline", "gone", 0, undefined, undefined, more);
    expect(notSentLine(offline())).toBe("The server didn't respond, so this may have gone through. Your answers are saved on this device.");
    expect(notSentLine(offline({ reason: "database_away_unsure" }))).toBe(questionWords.maybeSent);
    // Here nothing was stored, for sure.
    expect(notSentLine(offline({ neverSent: true }))).toBe(questionWords.noConnection);
    expect(notSentLine(offline({ reason: "database_away" }))).toBe(questionWords.noConnection);
    expect(notSentLine(new ApiError("internal", "fault", 500))).toBe(questionWords.notSent);
    expect(notSentLine(new ApiError("conflict", "Not now", 409))).toBe("");
  });

  it("make one plain line of a question", () => {
    expect(plainText("<p>Use <b>A</b>?</p>\n<ul><li>1 &lt; 2 &amp;amp; so</li></ul>")).toBe("Use A? 1 < 2 &amp; so");
  });

  it("say what you decided", () => {
    expect(answerSummary(reply("a", { decision: "approve" }))).toBe("You approved");
    expect(answerSummary(reply("a", { decision: "change", text: "Sync" }))).toBe("You changed it · “Sync”");
    expect(answerSummary(reply("a", { decision: "change", text: "Sync", note: "shorter" }))).toBe("You changed it · “Sync” · “shorter”");
    expect(answerSummary(reply("a", { decision: "reject", note: "no" }))).toBe("You rejected this · “no”");
    expect(answerSummary(reply("a", { skipped: true }))).toBe("You skipped this");
  });

  it("point to the versions where questions still wait, one line each", () => {
    const v = view(
      [q("a"), q("b"), q("r", { post_id: "p2", review: true }), q("c", { post_id: "p3" })],
      [],
      [post("p1", 1), post("p2", 2), post("p3", 3)],
    );
    expect(waitingElsewhere(v, undefined).map((e) => elsewhereLine(e, e.post?.seq, true))).toEqual([
      "2 questions are still waiting on version 1",
      "A review is waiting on version 2",
    ]);
    expect(elsewhereLine({ count: 1, reviews: 0 }, undefined, true)).toBe("A question is waiting in its own tab");
  });
});

it("words left at a question you skipped are not lost, not called unsent, and hold no version", () => {
  const v = view([q("a", { status: "answered" })], [reply("a", { skipped: true })], [post("p1", 1), post("p2", 2)]);
  const read = store({ a: { note: "Half an answer" } }).read;
  expect(unsentWords(v, read, "p1")).toEqual({ unsent: [], arrived: [] });
  expect(writingOn(v, "p1", read)).toBe(false);
});

describe("the question of a review", () => {
  const says = (text_html: string, review = true) => askedText({ text_html, review } as QuestionView);
  it("names the version without the title that stands right above it", () => {
    expect(says("<p>Approve “Plan “B” (draft)” (version 12)?</p>")).toBe("<p>Approve version 12?</p>");
  });
  it("keeps the agent's own words, and those of a question that is no review", () => {
    expect(says("<p>Approve the plan?</p>")).toBe("<p>Approve the plan?</p>");
    expect(says("<p>Approve “A” (version 1)?</p>", false)).toBe("<p>Approve “A” (version 1)?</p>");
  });
});
