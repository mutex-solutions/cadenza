import { describe, expect, it } from "vitest";
import type { PostView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { answerSummary, artifactCards } from "./cards.ts";
import { changesBody, correctedReplies, describeSpot, pinnedReplies, postParts } from "./spots.ts";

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
  it("names the drawing rather than its generated preview", () => {
    const source = {
      index: 2,
      file: { sha256: "b", name: "map.excalidraw", type: "application/octet-stream", size: 1, drawing: { shapes: 1, png: "a" } },
    };
    expect(describeSpot({ attachment: 1, x: 0.25, y: 0.5 }, { attachments: [...post.attachments, source] })).toBe("this drawing");
  });
  it("describes spots in plain words", () => {
    expect(describeSpot({ attachment: 0, block: "fix", line: 12, side: "old" }, post)).toBe("line 12 (old) of Fix");
    expect(describeSpot({ attachment: 0, block: "fix", line: 1, side: "new", file: "web/index.ts" }, post)).toBe(
      "line 1 of web/index.ts in Fix",
    );
    expect(describeSpot({ attachment: 0, block: "fix", line: 1, side: "old", file: "gone.txt" }, post)).toBe(
      "line 1 (old) of gone.txt in Fix",
    );
    expect(describeSpot({ attachment: 0, block: "demo", time_ms: 12_000 }, post)).toBe("0:12 in Demo");
    expect(describeSpot({ attachment: 1, x: 0.25, y: 0.5 }, post)).toBe("a spot in shot.webp");
    expect(describeSpot({ attachment: 1, x: 0.25, y: 0.5, w: 0.1, h: 0.1 }, post)).toBe("an area in shot.webp");
    expect(describeSpot({ attachment: 0, block: "other", quote: "a".repeat(50) })).toBe(`“${"a".repeat(40)}…” in other`);
    expect(describeSpot({ attachment: 3 })).toBe("attachment 4");
  });
  it("names the page of a part in a paged version", () => {
    const paged = {
      attachments: [
        {
          index: 0,
          template: "@pages",
          data: {
            slots: [
              { name: "intro", label: "Review" },
              { name: "rules", label: "Sharing / Link rules", heading: "Link rules" },
            ],
            pages: [
              { id: "start", title: "Review", slots: ["intro"] },
              { id: "sharing", title: "Sharing", slots: ["rules"] },
            ],
          },
        },
      ],
    } as unknown as PostView;
    expect(postParts(paged).map((p) => p.label)).toEqual(["Page Review", "Link rules, page Sharing"]);
    expect(describeSpot({ attachment: 0, block: "rules" }, paged)).toBe("Link rules, page Sharing");
    expect(describeSpot({ attachment: 0, block: "rules", quote: "A fixed link" }, paged)).toBe(
      "“A fixed link” in Link rules, page Sharing",
    );
  });
  it("lists the parts a request for changes can name", () => {
    expect(postParts(post)).toEqual([
      { key: "0:fix", label: "Fix", spot: { attachment: 0, block: "fix" } },
      { key: "0:demo", label: "Demo", spot: { attachment: 0, block: "demo" } },
      { key: "1", label: "shot.webp", spot: { attachment: 1 } },
    ]);
    expect(postParts(undefined)).toEqual([]);
  });
  it("tells parts with the same name apart, to pick and in what was sent", () => {
    const file = { sha256: "a", size: 1, type: "application/pdf", name: "report.pdf" };
    const slot = (name: string) => ({ name, label: "Summary" });
    const twins = {
      attachments: [
        { index: 0, file },
        { index: 1, file: { ...file, sha256: "b" } },
        { index: 2, data: { slots: [slot("short"), slot("long")] } },
        { index: 3, data: { slots: [slot("short")] } },
      ],
    } as Pick<PostView, "attachments">;
    expect(postParts(twins).map((p) => p.label)).toEqual([
      "report.pdf (attachment 1)",
      "report.pdf (attachment 2)",
      "Summary (short, attachment 3)",
      "Summary (long, attachment 3)",
      "Summary (attachment 4)",
    ]);
    expect(describeSpot({ attachment: 1 }, twins)).toBe("report.pdf (attachment 2)");
    expect(describeSpot({ attachment: 1, x: 0.5, y: 0.5 }, twins)).toBe("a spot in report.pdf (attachment 2)");
  });
  it("puts the part's name in the words for a server that would drop it", async () => {
    const part = postParts(post)[0]!;
    const on = (server?: string) =>
      ({ call: async () => (server ? { server } : Promise.reject(new Error("offline"))) }) as unknown as Parameters<typeof changesBody>[0];
    const pinned = { text: "Crop it", spot: { attachment: 0, block: "fix" } };
    for (const v of ["0.3.2", "0.3.2-rc.1", "v0.4.0", "1.0.0", "dev"]) expect(await changesBody(on(v), "Crop it", part)).toEqual(pinned);
    for (const v of ["0.3.1", "0.2.9", undefined]) {
      expect(await changesBody(on(v), "Crop it", part)).toEqual({ text: "On Fix: Crop it" });
    }
    expect(await changesBody(on("0.3.1"), "Crop it")).toEqual({ text: "Crop it" });
  });
  it("knows which answers were corrected since", () => {
    const note = reply("n", { question: undefined });
    expect([...correctedReplies([reply("a"), note, reply("b"), reply("c", { question: "other" })])]).toEqual(["a"]);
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
    expect(answerSummary(r, [post])).toBe("You requested changes on Fix · “Shorter”");
    expect(answerSummary({ ...r, spot: undefined })).toBe("You requested changes · “Shorter”");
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
