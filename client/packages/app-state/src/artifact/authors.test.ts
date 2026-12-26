import { describe, expect, it } from "vitest";
import type { Author, PostView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { answerersLine, isAnothers, mayChange, unknownOwner, writersOf } from "./authors.ts";
import { answerSummary, artifactCards } from "./cards.ts";
import { versionBy } from "./editing.ts";

const person = (id: string, name: string, extra: Partial<Author> = {}): Author => ({ id, handle: id, name, server: "cz.test", ...extra });
const long = person("long", "Long");
const mai = person("mai", "Mai");
const reply = (id: string, author?: Author, extra: Partial<ReplyView> = {}): ReplyView => ({
  id,
  kind: "answer",
  thread: "t1",
  question: `q_${id}`,
  delivered: true,
  created_at: 20,
  ...(author ? { author } : {}),
  ...extra,
});
const post = (id: string, seq: number, extra: object = {}): PostView => ({
  id,
  seq,
  title: "",
  attachments: [],
  created_at: seq,
  ...extra,
});
const view = (replies: ReplyView[], posts = [post("p1", 1)]): ThreadView => ({
  thread: {
    id: "t1",
    title: "T",
    status: "active",
    machine: "vm0",
    agent: "codex",
    posts: 1,
    open_questions: 0,
    updated_at: 0,
    kind: "agent",
  },
  posts,
  questions: replies.map((r) => ({
    id: r.question ?? "",
    post_id: "p1",
    text_html: "<p>?</p>",
    waiting: false,
    status: "answered",
    created_at: 1,
  })),
  replies,
});

describe("while it isn't certain whose the artifact is", () => {
  const nobodys = reply("a", undefined, { verdict: "approve" });
  const v = view([nobodys, reply("b", { ...mai, you: true }), reply("c", person("khoa", "Khoa"))]);

  it("only what carries an author has a name, and only yours is yours to change", () => {
    expect(v.replies.map(writersOf(v, unknownOwner))).toEqual(["", "You", "Khoa"]);
    expect(v.replies.map((r) => mayChange(r, unknownOwner))).toEqual([false, true, false]);
  });

  it("an answer without one says what was answered and not by whom", () => {
    expect(answerSummary(nobodys, [], "")).toBe("Approved");
    expect(answerSummary(reply("a", undefined, { choice: "Later" }), [], "")).toBe("Answered Later");
    const posts = [1, 2].map((n) => post(`p${n}`, n, { made_by: { kind: "owner" } }));
    expect(versionBy(posts, "p1", v.thread, () => "")).toBeUndefined();
  });
});

describe("writersOf", () => {
  it("still tells namesakes' answers apart after one person's agent comments", () => {
    const answers = [reply("a", mai), reply("b", person("mai2", "Mai"))];
    const agent = reply("c", { ...mai, name: "Helper, agent of @mai" }, { kind: "note", question: undefined });
    const who = writersOf(view([...answers, agent]));
    expect(answers.map(who)).toEqual(["Mai (@mai)", "Mai (@mai2)"]);
  });

  it("names the others on your own artifact, and calls the rest yours", () => {
    const v = view([reply("a"), reply("b", mai)]);
    expect(v.replies.map(writersOf(v))).toEqual(["You", "Mai"]);
  });

  it("names its owner on somebody else's, and you as you", () => {
    const v = view([reply("a"), reply("b", { ...mai, you: true }), reply("c", person("khoa", ""))]);
    expect(v.replies.map(writersOf(v, long))).toEqual(["Long", "You", "@khoa"]);
  });

  it("puts the handle beside a name two people have, or that could be taken for you", () => {
    const v = view([reply("a"), reply("b", person("fake", "long")), reply("c", person("sly", "You")), reply("d", person("", ""))]);
    expect(v.replies.map(writersOf(v, long))).toEqual(["Long (@long)", "long (@fake)", "You (@sly)", "Somebody"]);
    expect(isAnothers(writersOf(v, long)(v.replies[2]))).toBe(true);
    expect(isAnothers("You")).toBe(false);
  });
});

describe("writersOf without ids", () => {
  it("tells two people of one name apart, as only the owner is sent ids", () => {
    const v = view([reply("a", person("", "Mai", { handle: "mai" })), reply("b", person("", "Mai", { handle: "mai2" }))]);
    expect(v.replies.map(writersOf(v, long))).toEqual(["Mai (@mai)", "Mai (@mai2)"]);
  });
});

describe("answers with names", () => {
  it("says who gave each", () => {
    expect(answerSummary(reply("a", mai, { verdict: "approve" }), [], "Mai")).toBe("Mai approved");
    expect(answerSummary(reply("a", mai, { skipped: true }), [], "Mai")).toBe("Mai skipped this");
    expect(answerSummary(reply("a", mai, { verdict: "request_changes", text: "fix A" }), [], "Mai")).toBe(
      "Mai asked for changes · “fix A”",
    );
    expect(answerSummary(reply("a", mai, { decision: "reject" }), [], "Mai")).toBe("Mai rejected this");
    expect(answerSummary(reply("a", mai, { choice: "MoMo" }), [], "Mai")).toBe("Mai answered MoMo");
  });

  it("lets the owner change anybody's answer, and everybody else only their own", () => {
    const v = view([
      reply("owners"),
      reply("mine", { ...mai, you: true }),
      reply("khoas", person("khoa", "Khoa")),
      reply("fresh", person("khoa", "Khoa"), { delivered: false }),
    ]);
    const can = (owner?: Author) =>
      artifactCards(v, "p1", owner).answered.map((c) => [c.reply.id, c.canAnswerAgain, c.canTakeBack] as const);
    expect(can(long)).toEqual([
      ["owners", false, false],
      ["mine", true, false],
      ["khoas", false, false],
      ["fresh", false, false],
    ]);
    expect(can()).toEqual([
      ["owners", true, false],
      ["mine", true, false],
      ["khoas", true, false],
      ["fresh", false, true],
    ]);
    expect([mayChange(v.replies[2]!), mayChange(v.replies[2]!, long)]).toEqual([true, false]);
  });
});

describe("versions with names", () => {
  const posts = [
    post("p1", 1, { made_by: { kind: "owner" } }),
    post("p2", 2, { made_by: { kind: "person" }, author: mai }),
    post("p3", 3, { made_by: { kind: "person" }, author: { ...mai, you: true } }),
    post("p4", 4, { made_by: { kind: "agent", agent: "codex", machine: "vm0" } }),
  ];
  const thread = view([]).thread;
  const by = (owner?: Author) => posts.map((p) => versionBy(posts, p.id, thread, writersOf(view([], posts), owner)));

  it("says who made each", () => {
    expect(by()).toEqual(["By you", "By Mai", "By you", "By Codex on vm0"]);
    expect(by(long)).toEqual(["By Long", "By Mai", "By you", "By Codex on vm0"]);
  });
});

describe("answerersLine", () => {
  it("says who else can answer, and that the first counts", () => {
    expect(answerersLine([])).toBe("");
    expect(answerersLine([mai])).toBe("You or Mai can answer. The first answer counts.");
    expect(answerersLine([long, mai])).toBe("You, Long or Mai can answer. The first answer counts.");
    expect(answerersLine([long, mai, mai])).toBe("You or 3 others can answer. The first answer counts.");
    expect(answerersLine([long], 2)).toBe("You or 2 others can answer. The first answer counts.");
  });
});
