import { describe, expect, it } from "vitest";
import { type Asked, type Words } from "@cadenza/app-state";
import type { QuestionView, ReplyView } from "@cadenza/app-transport/api";
import { choose, inPlace, questionCard, wordsLabel, type CardContext } from "./questionCard";

const q = (over: Partial<QuestionView> = {}): QuestionView => ({
  id: "q1",
  text_html: "<p>Which?</p>",
  choices: ["A", "B"],
  waiting: false,
  status: "open",
  created_at: 0,
  ...over,
});
const reply = (over: Partial<ReplyView> = {}): ReplyView => ({
  id: "r1",
  kind: "answer",
  thread: "t1",
  question: "q1",
  choice: "A",
  delivered: false,
  created_at: Date.now(),
  ...over,
});
const context: CardContext = {
  agent: "Codex",
  position: "2 of 3",
  posts: [],
  together: true,
  canQueue: true,
  busy: false,
  who: () => "You",
  answering: "",
};
const card = (a: Partial<Asked>, words: Words = {}, c: Partial<CardContext> = {}) =>
  questionCard({ q: q(), state: "open", ...a }, () => words, { ...context, ...c });
const acts = (c: ReturnType<typeof card>) => c.buttons.map((b) => b.act);

describe("a question's card", () => {
  it("offers Skip, Add to queue and Send, the last two once there is an answer", () => {
    const empty = card({});
    expect(empty.head).toBe("2 of 3 · Codex asks");
    expect(empty.buttons.map((b) => [b.act, !!b.off])).toEqual([
      ["skip", false],
      ["queue", true],
      ["send", true],
    ]);
    expect(card({}, { note: "well" }).buttons.some((b) => b.off)).toBe(false);
  });
  it("says what Skip and Add to queue do where it is asked to, only beside both of them", () => {
    const explain = { explain: true };
    const hint = "Add to queue saves your answer to send later. Skip tells the agent you won't answer.";
    expect(card({}, {}, explain).hint).toBe(hint);
    expect(card({}, { choice: "A" }, explain).hint).toBe(hint);
    expect(card({}).hint).toBeUndefined();
    expect(card({}, {}, { ...explain, together: false, canQueue: false }).hint).toBeUndefined();
    expect(card({ state: "waiting" }, { choice: "A" }, explain).hint).toBeUndefined();
  });
  it("doesn't repeat the question the artifact is named after, until your answer is sent", () => {
    expect(card({}, {}, { title: "Which?" }).html).toBe("");
    expect(card({}, {}, { title: "Colours" }).html).toBe("<p>Which?</p>");
    expect(card({ state: "waiting" }, { choice: "A" }, { title: "Which?" }).html).toBe("");
    expect(card({ state: "answered", reply: reply({}) }, {}, { title: "Which?" }).html).toBe("<p>Which?</p>");
  });
  it("offers only Send where the server takes one answer at a time", () => {
    expect(acts(card({}, {}, { together: false, canQueue: false }))).toEqual(["send"]);
  });
  it("can't be used while an answer is on its way, and shows what went wrong", () => {
    const c = card({}, { choice: "A" }, { busy: true, error: "No connection." });
    expect(c.buttons.every((b) => b.off)).toBe(true);
    expect(c.error).toBe("No connection.");
  });
  it("shows a waiting answer with Change and Remove", () => {
    const c = card({ state: "waiting" }, { choice: "B", note: " soon ", queued: "1" });
    expect(c).toMatchObject({ open: false, said: "B · “soon”", state: "Waiting to be sent", choices: [] });
    expect(acts(c)).toEqual(["change", "take-out"]);
  });
  it("takes an answer back until the agent has it, then offers another", () => {
    const sent = card({ state: "answered", reply: reply() });
    expect(sent).toMatchObject({ said: "You answered A", state: "just now · Not picked up yet" });
    expect(sent.buttons).toMatchObject([{ act: "take-back", label: "Change" }]);
    expect(acts(card({ state: "answered", reply: reply({ delivered: true }) }))).toEqual(["again"]);
    expect(card({ state: "skipped", reply: reply({ skipped: true }) }).buttons[0]!.label).toBe("Answer after all");
  });
  it("has nothing to press once it was taken back", () => {
    expect(card({ state: "withdrawn" })).toMatchObject({ head: "Withdrawn", state: "Codex took this question back", buttons: [] });
  });
  it("shows a proposal apart from the question, with its reason and three decisions", () => {
    const c = card({ q: q({ choices: undefined, ask_html: "<p>OK?</p>", proposal_html: "<p>Do it</p>", reason: "Safer." }) });
    expect(c).toMatchObject({ html: "<p>OK?</p>", proposal: "<p>Do it</p>", reason: "Safer." });
    expect(c.choices.map((x) => x.text)).toEqual(["Approve", "Change", "Reject"]);
  });
});

describe("a change to a proposal", () => {
  const p = q({ choices: undefined, proposal_html: "<p>Do it</p>" });
  it("shows the new wording and the reason", () => {
    const words = { decision: "change", note: "Do it hourly", why: "Faster." };
    expect(card({ q: p }, words).words).toMatchObject({ text: "Do it hourly\nFaster.", empty: false });
    expect(card({ q: p, state: "waiting" }, { ...words, queued: "1" }).said).toBe("Change · “Do it hourly” · “Faster.”");
  });
  it("still asks for the wording when there is only a reason", () => {
    const c = card({ q: p }, { decision: "change", why: "Faster." });
    expect(c.words).toMatchObject({ text: "The new wording\nFaster.", empty: true });
    expect(c.buttons.find((b) => b.act === "send")!.off).toBe(true);
  });
  it("leaves the reason out of another decision", () => {
    expect(card({ q: p }, { decision: "approve", note: "Good", why: "Faster." }).words!.text).toBe("Good");
  });
});

describe("picking", () => {
  it("is undone by a second tap", () => {
    expect(choose(q(), {}, 1)).toMatchObject({ choice: "B" });
    expect(choose(q(), { choice: "B", note: "x" }, 1)).toEqual({ note: "x" });
    const p = q({ proposal_html: "<p>x</p>" });
    expect(choose(p, {}, 2)).toMatchObject({ decision: "reject" });
    expect(choose(p, { decision: "reject" }, 2)).toEqual({});
  });
  it("changes what the field for your words is for", () => {
    expect(wordsLabel(q(), {})).toBe("Write your own…");
    expect(wordsLabel(q(), { choice: "A" })).toBe("Add a note (optional)");
    expect(wordsLabel(q({ proposal_html: "x" }), { decision: "change" })).toBe("The new wording");
  });
});

it("a place shows the question you are at, then a few finished ones or a line that counts them", () => {
  const item = (id: string, state: Asked["state"]): Asked => ({ q: q({ id }), state });
  const open = [item("a", "open"), item("b", "open")];
  const ids = (p: { cards: Asked[] }) => p.cards.map((a) => a.q.id);
  expect(ids(inPlace([...open, item("c", "answered")], "b"))).toEqual(["b", "c"]);
  const done = ["c", "d", "e"].map((id) => item(id, "answered"));
  const many = inPlace([...open, ...done, item("f", "withdrawn")], undefined);
  expect(ids(many)).toEqual(["a"]);
  expect(many.folded).toBe("3 answered · 1 withdrawn");
});

describe("a card whose answer has files", () => {
  const files = JSON.stringify([1, 2].map((n) => ({ id: `${n}`, name: `${n}.png`, size: 1, type: "image/png" })));
  it("counts them, open and waiting", () => {
    expect(card({}, { note: "Here", files })).toMatchObject({
      words: { text: "Here" },
      attach: { count: 2, label: "Attach files, 2 attached" },
    });
    const up = JSON.stringify(
      (JSON.parse(files) as { name: string }[]).map((f) => ({ ...f, ref: { sha256: f.name, name: f.name, size: 1, type: "image/png" } })),
    );
    expect(card({ state: "waiting" }, { choice: "A", files: up, queued: "1" }).said).toBe("A · 2 files");
  });
  it("sends and queues nothing while one goes up, but can be skipped", () => {
    const c = card({}, { choice: "A", files }, { goingUp: true });
    expect(c.buttons.map((b) => [b.act, !!b.off])).toEqual([
      ["skip", false],
      ["queue", true],
      ["send", true],
    ]);
  });
});
