import type { PostView, QuestionView, ReplyView } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { titleAsks, withoutAskedPart } from "./once.ts";

const TITLE = "Delete `old.js`?";
const question = (x: Partial<QuestionView> = {}): QuestionView => ({
  id: "q1",
  post_id: "p1",
  text_html: "<p>Delete <code>old.js</code>?</p>\n",
  waiting: false,
  status: "open",
  created_at: 0,
  ...x,
});
const part = (name: string, html: string) => ({ name, block: "text", label: name, value: { html } });
const post = (what = "<p>Delete <code>old.js</code>?</p>", template = "decision") =>
  ({
    id: "p1",
    attachments: [{ index: 0, template, data: { template, slots: [part("what", what), part("why", "<p>It fails.</p>")] } }],
  }) as unknown as PostView;
const parts = (p: PostView) => (p.attachments[0]?.data as { slots: { name: string }[] }).slots.map((s) => s.name);

describe("a question an agent asks on its own", () => {
  it("is known in the artifact's title, whatever marks of Markdown that keeps", () => {
    expect(titleAsks(question(), TITLE)).toBe(true);
    expect(titleAsks(question(), "Old files")).toBe(false);
    expect(titleAsks(question(), undefined)).toBe(false);
    // The title is only its first line.
    expect(titleAsks(question({ text_html: "<p>Delete it?</p><p>It is old.</p>" }), "Delete it?")).toBe(false);
  });

  it("isn't said again by the part Decision, also when that has only its first line", () => {
    expect(parts(withoutAskedPart(post(), [question()], []))).toEqual(["why"]);
    const long = question({ text_html: "<p>Delete it?</p><p>It is old.</p>" });
    expect(parts(withoutAskedPart(post("<p>Delete it?</p>"), [long], []))).toEqual(["why"]);
    expect(parts(withoutAskedPart(post(), [question({ status: "answered" })], []))).toEqual(["why"]);
  });

  it("keeps that part where no card says it, and where something is pinned to it", () => {
    const at = { attachment: 0, block: "what" };
    const pinned = { id: "r1", post: "p1", spot: at } as unknown as ReplyView;
    const same = post();
    for (const [p, questions, replies] of [
      [same, [], []],
      [same, [question({ post_id: "p2" })], []],
      [same, [question({ status: "replaced" })], []],
      [same, [question({ text_html: "<p>Ship it?</p>" })], []],
      [same, [question(), question({ id: "q2", at })], []],
      [same, [question()], [pinned]],
      [post(undefined, "research"), [question()], []],
    ] as [PostView, QuestionView[], ReplyView[]][])
      expect(withoutAskedPart(p, questions, replies)).toBe(p);
  });
});
