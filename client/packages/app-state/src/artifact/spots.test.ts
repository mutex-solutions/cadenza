import { describe, expect, it } from "vitest";
import type { PostView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { answerSummary, artifactCards } from "./cards.ts";
import { canvasReaders } from "./readers.ts";
import { describeSpot, pinnedReplies, postParts } from "./spots.ts";

const reply = (id: string, extra: Partial<ReplyView> = {}): ReplyView => ({
  id,
  kind: "answer",
  thread: "t",
  question: "q",
  post: "p",
  created_at: 0,
  delivered: true,
  ...extra,
});

describe("spots", () => {
  const post = {
    id: "p",
    seq: 1,
    title: "x",
    created_at: 0,
    attachments: [
      {
        index: 0,
        template: "bug-fix",
        data: {
          slots: [
            { name: "fix", label: "Fix" },
            { name: "demo", label: "Demo" },
          ],
        },
      },
      { index: 1, file: { sha256: "a", size: 1, type: "image/webp", name: "shot.webp" } },
    ],
  } as PostView;
  it("describes spots in plain words", () => {
    expect(describeSpot({ attachment: 0, block: "fix", line: 12, side: "old" }, post)).toBe("line 12 (old) of Fix");
    expect(describeSpot({ attachment: 0, block: "demo", time_ms: 12_000 }, post)).toBe("0:12 in Demo");
    expect(describeSpot({ attachment: 1, x: 0.25, y: 0.5 }, post)).toBe("spot at 25% across, 50% down in shot.webp");
    expect(describeSpot({ attachment: 1, x: 0.25, y: 0.5, w: 0.1, h: 0.1 }, post)).toBe("area at 25% across, 50% down in shot.webp");
    expect(describeSpot({ attachment: 0, block: "other", quote: "a".repeat(50) })).toBe(`“${"a".repeat(40)}…” in other`);
    expect(describeSpot({ attachment: 3 })).toBe("attachment 4");
  });
  it("lists the parts a request for changes can name", () => {
    expect(postParts(post)).toEqual([
      { key: "0:fix", label: "Fix", spot: { attachment: 0, block: "fix" } },
      { key: "0:demo", label: "Demo", spot: { attachment: 0, block: "demo" } },
      { key: "1", label: "shot.webp", spot: { attachment: 1 } },
    ]);
    expect(postParts(undefined)).toEqual([]);
  });
  it("pins comments and the standing request for changes, not one corrected since", () => {
    const spot = { attachment: 0 };
    const old = reply("a", { verdict: "request_changes", spot });
    const comment = reply("b", { kind: "comment", question: undefined, spot });
    const now = reply("c", { verdict: "request_changes", spot });
    expect(pinnedReplies([old, comment]).map((r) => r.id)).toEqual(["a", "b"]);
    expect(pinnedReplies([old, comment, now]).map((r) => r.id)).toEqual(["b", "c"]);
    expect(pinnedReplies([old, comment, reply("d", { verdict: "approve" })]).map((r) => r.id)).toEqual(["b"]);
    expect(pinnedReplies([reply("e", { kind: "note", question: undefined, spot })])).toEqual([]);
  });
  it("says which part you asked to change", () => {
    const r = reply("a", { verdict: "request_changes", spot: { attachment: 0, block: "fix" }, text: "Shorter" });
    expect(answerSummary(r, [post])).toBe("You asked for changes on Fix · “Shorter”");
    expect(answerSummary({ ...r, spot: undefined })).toBe("You asked for changes · “Shorter”");
  });
});

describe("answering again", () => {
  const view = (review: boolean, delivered: boolean, posts = ["p"]) =>
    ({
      thread: { id: "t" },
      posts: posts.map((id, i) => ({ id, seq: i + 1, attachments: [] })),
      questions: [{ id: "q", post_id: "p", review, status: "answered", text_html: "", created_at: 0, waiting: false }],
      replies: [reply("a", { delivered })],
    }) as unknown as ThreadView;
  const again = (v: ThreadView) => artifactCards(v, "p").answered.map((c) => [c.canTakeBack, c.canAnswerAgain]);
  it("waits until the agent has the answer", () => {
    expect(again(view(false, false))).toEqual([[true, false]]);
    expect(again(view(false, true))).toEqual([[false, true]]);
  });
  it("is off for a review of an older version, not for a question", () => {
    expect(again(view(true, true))).toEqual([[false, true]]);
    expect(again(view(true, true, ["p", "p2"]))).toEqual([[false, false]]);
    expect(again(view(false, true, ["p", "p2"]))).toEqual([[false, true]]);
  });
});

describe("canvas readers", () => {
  const client = (answers: Record<string, unknown>) =>
    ({
      call: async (name: string) => {
        if (!(name in answers)) throw new Error("offline");
        return answers[name];
      },
    }) as unknown as Parameters<typeof canvasReaders>[0];
  it("asks for this canvas, or for a new one", async () => {
    const c = client({ "artifact-access": { readers: 3 }, access: { level: 4, new_readers: 5 } });
    expect(await canvasReaders(c, "t")).toBe(3);
    expect(await canvasReaders(c)).toBe(5);
  });
  it("is unknown on an older server or without a connection", async () => {
    expect(await canvasReaders(client({ access: { level: 4 } }))).toBeUndefined();
    expect(await canvasReaders(client({}), "t")).toBeUndefined();
  });
});
