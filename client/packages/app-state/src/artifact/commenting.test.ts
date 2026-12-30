import { describe, expect, it, vi } from "vitest";
import type { PostView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import {
  begunComments,
  begunSpot,
  endSpotTry,
  keepSpotDraft,
  moveSpotDraft,
  settleSpots,
  spotDraft,
  onSpots,
  spotOnce,
} from "../questions/queue.ts";
import {
  commentButtonName,
  commenting,
  commentSaid,
  commentsOn,
  wordsListed,
  draftSpot,
  headingCounts,
  headingLabels,
  placeName,
} from "./commenting.ts";
import { sendWords, wordsKey, type Words } from "./unsent.ts";

const post = (by?: string) => ({ id: "p", attachments: [], ...(by ? { made_by: { kind: by } } : {}) }) as unknown as PostView;
const view = (kind: string | undefined, extra: object = {}) =>
  ({ thread: { kind }, posts: [], replies: [], ...extra }) as unknown as ThreadView;
const reply = (id: string, extra: Partial<ReplyView>): ReplyView => ({
  id,
  kind: "comment",
  thread: "t",
  post: "p",
  created_at: 0,
  delivered: false,
  ...extra,
});

describe("who has a comment button", () => {
  it("is on work of an agent and on an agent's version of your canvas", () => {
    expect(commenting(view(undefined), post())).toBe("write");
    expect(commenting(view("canvas"), post("agent"))).toBe("write");
  });

  it("lets editors pin on shared drawings but never on a copy", () => {
    expect(commenting(view("drawing"), post("owner"), false, true)).toBe("write");
    expect(commenting(view("drawing"), post("owner"), true, true)).toBe("read");
    expect(commenting(view("drawing", { origin: { sender: "Lan" } }), post("owner"), false, true)).toBe("none");
    expect(commenting(view("drawing"), post("owner"))).toBe("none");
  });

  it("is not on your own note, on a copy, or without a version", () => {
    expect(commenting(view("canvas"), post("owner"))).toBe("none");
    expect(commenting(view("upload"), post())).toBe("none");
    expect(commenting(view(undefined, { origin: { sender: "Lan" } }), post())).toBe("none");
    expect(commenting(view(undefined), undefined)).toBe("none");
  });

  it("only reads for someone who can only view, and stays away where nobody comments", () => {
    expect(commenting(view(undefined), post(), true)).toBe("read");
    expect(commenting(view("canvas"), post("owner"), true)).toBe("none");
  });
});

describe("the names", () => {
  it("say the part and how many comments it has", () => {
    expect(commentButtonName("Summary", 0)).toBe("Comment on Summary");
    expect(commentButtonName("The change", 1)).toBe("1 comment on The change");
    expect(commentButtonName("Numbers", 2)).toBe("2 comments on Numbers");
    expect(commentButtonName("", 0)).toBe("Comment on the text");
    expect(placeName({ label: "" })).toBe("the text");
  });

  it("tell two headings with the same words apart, and cut a very long one", () => {
    expect(headingLabels(["Checks", " Release\n notes ", "Checks"])).toEqual(["Checks", "Release notes", "Checks (2)"]);
    expect(headingLabels(["x".repeat(200)])[0]).toBe(`${"x".repeat(80)}…`);
  });

  it("give no two headings the same name, also when one says a number itself or another text has the words", () => {
    expect(headingLabels(["Checks", "Checks", "Checks (2)"])).toEqual(["Checks", "Checks (3)", "Checks (2)"]);
    expect(headingLabels(["Checks (2)", "Checks", "Checks", "Checks"])).toEqual(["Checks (2)", "Checks", "Checks (3)", "Checks (4)"]);
    expect(headingLabels(["Checks", "Rules"], ["Checks"])).toEqual(["Checks (2)", "Rules"]);
  });
});

describe("the comments of a place", () => {
  const part = { label: "Numbers", spot: { attachment: 0, block: "numbers" } };
  const replies = [
    reply("a", { spot: { attachment: 0, block: "numbers", x: 0.5, y: 0.5 }, text: "here" }),
    reply("b", { spot: { attachment: 0, block: "summary" }, text: "other part" }),
    reply("c", { spot: { attachment: 0, block: "numbers" }, text: "other version", post: "p2" }),
    reply("d", { kind: "note", text: "On “Release notes”: too long" }),
    reply("e", { kind: "note", text: "About all of it" }),
    reply("f", { kind: "note", text: "On “Checks (2)”: missing" }),
    reply("g", { kind: "note", text: "On “Checks”: fine", question: "q" }),
  ];
  const ids = (label: string) => commentsOn(replies, "p", { label }).map((r) => r.id);

  it("are the pins on that part of that version", () => {
    expect(commentsOn(replies, "p", part).map((r) => r.id)).toEqual(["a"]);
  });

  it("are the notes that name a heading, and for the text as a whole every note", () => {
    expect(ids("Release notes")).toEqual(["d"]);
    expect(ids("Checks")).toEqual([]);
    expect(ids("")).toEqual(["d", "e", "f"]);
    expect(headingCounts(replies, "p")).toEqual({ "": 3, "Release notes": 1, "Checks (2)": 1 });
  });

  it.each(["constructor", "__proto__", "The “old”: option", "Say “hello”: how to use it"])(
    "are as many as they are counted at %s",
    (label) => {
      const said = [reply("n", commentSaid({ label }, "ok"))];
      expect(commentsOn(said, "p", { label })).toHaveLength(1);
      expect(headingCounts(said, "p")[label]).toBe(1);
    },
  );

  it("are counted at no more than a heading's words, however long the line and whatever it repeats", () => {
    const counts = headingCounts([reply("n", { kind: "note", text: `On “${"”: ".repeat(6000)}` })], "p");
    expect(counts[""]).toBe(1);
    expect(Object.keys(counts).join("").length).toBeLessThan(20_000);
  });

  it("are counted for a bounded number of labels when many notes could name many, and still for a plain one", () => {
    const many = Array.from({ length: 300 }, (_, i) => reply(`m${i}`, { kind: "note", text: `On “${i}${"”: ".repeat(50)}` }));
    const counts = headingCounts([...many, reply("n", commentSaid({ label: "Costs" }, "ok"))], "p");
    expect(Object.keys(counts).length).toBeLessThanOrEqual(1001);
    expect(counts[""]).toBe(301);
    expect(counts.Costs).toBe(1);
  });

  it("are counted at the longest heading there is, also with emojis and a number", () => {
    const [, , label] = headingLabels(Array(3).fill("🚀".repeat(90))) as [string, string, string];
    expect(headingCounts([reply("n", commentSaid({ label }, "ok"))], "p")[label]).toBe(1);
  });

  it("are found again on a long heading with an emoji where it is cut", () => {
    const label = headingLabels([`${"x".repeat(79)}🚀 launch`])[0]!;
    const { kind, text } = commentSaid({ label }, "Why?");
    // The server keeps text as UTF-8, which has no half characters.
    const kept = new TextDecoder().decode(new TextEncoder().encode(text));
    expect(commentsOn([reply("n", { kind, text: kept })], "p", { label })).toHaveLength(1);
  });

  it("are sent with the spot, or with the heading in the words", () => {
    expect(commentSaid(part, "Why?")).toEqual({ kind: "comment", text: "Why?", spot: part.spot });
    expect(commentSaid({ label: "Checks" }, "Why?")).toEqual({ kind: "note", text: "On “Checks”: Why?" });
    expect(commentSaid({ label: "" }, "Why?")).toEqual({ kind: "note", text: "Why?" });
    const sent = commentSaid({ label: "Checks" }, "Why?");
    expect(commentsOn([reply("n", sent)], "p", { label: "Checks" })).toHaveLength(1);
  });
});

describe("the words of a comment among those on its place", () => {
  it("leave out the heading they were sent with, and nothing a person wrote", () => {
    const said = commentSaid({ label: "Checks" }, "Why?");
    expect(wordsListed(said, { label: "Checks" })).toBe("Why?");
    expect(wordsListed(said, { label: "" })).toBe("On “Checks”: Why?");
    expect(wordsListed(said, { label: "Checks", spot: { attachment: 0 } })).toBe("On “Checks”: Why?");
    expect(wordsListed({ text: "Why?" }, { label: "Checks" })).toBe("Why?");
  });
});

describe("words begun on a place", () => {
  const device = () => {
    const kept = new Map<string, Words>();
    return { read: (k: string) => kept.get(k) ?? {}, keep: (k: string, w: Words) => void kept.set(k, w) };
  };
  const numbers = draftSpot({ label: "Numbers", spot: { attachment: 0, block: "numbers" } });
  const checks = draftSpot({ label: "Checks" });

  it("are kept for each place on its own, and go when emptied", () => {
    const store = device();
    const { read, keep } = onSpots(store);
    const [one, two] = [wordsKey.spot("p", numbers), wordsKey.spot("p", checks)];
    keep(one, { text: "one" });
    keep(two, { text: "two" });
    expect(read(one).text).toBe("one");
    expect(spotDraft(store.read, "p", checks)).toBe("two");
    keep(one, { text: " " });
    expect(read(one)).toEqual({});
    expect(spotDraft(store.read, "p", checks)).toBe("two");
  });

  it("stay after a lost answer, are sent again under the same id, and go once the artifact shows them", async () => {
    const store = device();
    const words = onSpots(store);
    const at = wordsKey.spot("p", checks);
    const ids: string[] = [];
    const send = () =>
      sendWords(
        (w) => words.keep(at, w),
        { ...words.read(at), text: "Why?" },
        (once) => {
          ids.push(once({ post_id: "p", ...commentSaid({ label: "Checks" }, "Why?") }).send_id);
          return Promise.reject(new Error("lost"));
        },
      ).catch(() => undefined);
    await send();
    expect(words.read(at)).toMatchObject({ text: "Why?", failed: "1" });
    await send();
    expect(ids[1]).toBe(ids[0]);
    const arrived = reply("n", { kind: "note", text: "On “Checks”: Why?", send_id: ids[0] });
    settleSpots({ posts: [post()], replies: [arrived] } as unknown as ThreadView, store);
    expect(words.read(at)).toEqual({});
  });

  it("keep the artifacts attached to them, on the same part and on another, until those went", () => {
    const store = device();
    const words = onSpots(store);
    const picture = { attachment: 0, block: "before", x: 0.5, y: 0.5 };
    const [one, two] = [
      { id: "a1", title: "Price list" },
      { id: "a2", title: "Plan" },
    ].map((a) => JSON.stringify([a]));
    // Attached before a word is written.
    words.keep(wordsKey.spot("p", checks), { artifacts: one });
    keepSpotDraft(store, "p", checks, "See this");
    expect(words.read(wordsKey.spot("p", checks))).toEqual({ text: "See this", artifacts: one });
    moveSpotDraft(store, "p", checks, picture);
    const at = wordsKey.spot("p", picture);
    expect(words.read(at).artifacts).toBe(one);
    const sent = spotOnce(store, "p", picture, { kind: "comment", text: "See this", spot: picture, artifacts: ["a1"] });
    // Another one picked while it was on its way stays, for a new comment.
    words.keep(at, { ...words.read(at), artifacts: two });
    const there = { posts: [post()], replies: [reply("n", { send_id: sent.send_id })] } as unknown as ThreadView;
    settleSpots(there, store);
    expect(words.read(at).artifacts).toBe(two);
    words.keep(at, { ...words.read(at), artifacts: one });
    endSpotTry(store, "p", picture, sent.send_id, "See this");
    expect(words.read(at)).toEqual({});
  });

  it("stay when the server has a longer comment that only ends the same", () => {
    const store = device();
    const words = "Change “Date”: Monday";
    keepSpotDraft(store, "p", checks, words);
    const sent = spotOnce(store, "p", checks, { post_id: "p", ...commentSaid({ label: "Checks" }, words) });
    const there = { posts: [post()], replies: [reply("n", sent)] } as unknown as ThreadView;
    keepSpotDraft(store, "p", checks, "Monday");
    settleSpots(there, store);
    expect(spotDraft(store.read, "p", checks)).toBe("Monday");
    keepSpotDraft(store, "p", checks, words);
    settleSpots(there, store);
    expect(spotDraft(store.read, "p", checks)).toBe("");
  });

  it("move to the part that was pointed at, but never over words that wait there", () => {
    const store = device();
    const picture = { attachment: 0, block: "before", x: 0.5, y: 0.5 };
    keepSpotDraft(store, "p", numbers, "This label");
    moveSpotDraft(store, "p", numbers, picture);
    expect([spotDraft(store.read, "p", numbers), spotDraft(store.read, "p", picture)]).toEqual(["", "This label"]);
    keepSpotDraft(store, "p", numbers, "Another");
    moveSpotDraft(store, "p", numbers, picture);
    expect([spotDraft(store.read, "p", numbers), spotDraft(store.read, "p", picture)]).toEqual(["Another", "This label"]);
    moveSpotDraft(store, "p", picture, { ...picture, x: 0.1 });
    expect(spotDraft(store.read, "p", picture)).toBe("This label");
  });

  it("are listed with the exact spot they were begun on, so they can be opened there again", () => {
    const store = device();
    const point = { attachment: 0, block: "before", x: 0.25, y: 0.75 };
    keepSpotDraft(store, "p", point, "This label");
    keepSpotDraft(store, "p", checks, "Add one");
    store.keep(wordsKey.comment("p"), { text: "All good" });
    const begun = begunComments({ posts: [post()] }, store.read);
    expect(begun.map(({ text, about, place }) => [text, about, place])).toEqual([
      ["All good", "the whole version", undefined],
      ["This label", "a spot in before", { label: "before", spot: point }],
      ["Add one", "Checks", { label: "Checks" }],
    ]);
  });

  it("go back to that spot when the part is chosen again, and to another one that is pointed at", () => {
    const store = device();
    const part = { attachment: 0, block: "before" };
    const point = { ...part, x: 0.25, y: 0.75 };
    expect(begunSpot(store.read, "p", part)).toEqual(part);
    keepSpotDraft(store, "p", point, "This label");
    // Its files and a failed send go through the other store: the spot stays.
    const words = onSpots(store);
    const at = wordsKey.spot("p", part);
    words.keep(at, { ...words.read(at), failed: "1" });
    expect(begunSpot(store.read, "p", part)).toEqual(point);
    expect(begunSpot(store.read, "p", { ...part, x: 0.5, y: 0.5 })).toEqual({ ...part, x: 0.5, y: 0.5 });
    // Pointing again inside the same part counts, also when nothing more is typed.
    moveSpotDraft(store, "p", point, { ...part, x: 0.5, y: 0.5 });
    expect(begunSpot(store.read, "p", part)).toEqual({ ...part, x: 0.5, y: 0.5 });
    expect(words.read(at).text).toBe("This label");
    moveSpotDraft(store, "p", point, { attachment: 1, x: 0.1, y: 0.1 });
    expect(begunSpot(store.read, "p", { attachment: 1 })).toEqual({ attachment: 1, x: 0.1, y: 0.1 });
  });

  it("from an earlier version of the app are listed on their part", () => {
    const store = device();
    const ids = ["0:sum", "0:shots:Image 2", "1::", "-1:text:A: b:"];
    store.keep(wordsKey.spots("p"), { list: JSON.stringify(ids.map((id) => ({ id, text: "Half" }))) });
    expect(begunComments({ posts: [post()] }, store.read).map((c) => c.place?.spot ?? c.place?.label)).toEqual([
      { attachment: 0, block: "sum" },
      { attachment: 0, block: "shots", quote: "Image 2" },
      { attachment: 1 },
      "A: b",
    ]);
  });

  it("take their files along to the part that was pointed at", () => {
    const store = device();
    const words = onSpots(store);
    const files = JSON.stringify([{ id: "f1", name: "Red.png", size: 1, type: "image/png" }]);
    const second = { attachment: 0, block: "gallery", quote: "Image 2", x: 0.5, y: 0.5 };
    words.keep(wordsKey.spot("p", { attachment: 0, block: "gallery" }), { text: "Too red", files });
    moveSpotDraft(store, "p", { attachment: 0, block: "gallery" }, second);
    expect(words.read(wordsKey.spot("p", second))).toEqual({ text: "Too red", files });
    expect(words.read(wordsKey.spot("p", { attachment: 0, block: "gallery" }))).toEqual({});
  });
});

it("numbers equal headings without trying the same suffix over and over", () => {
  const has = vi.spyOn(Set.prototype, "has");
  try {
    const labels = headingLabels(Array(30).fill("Notes"));
    const checks = has.mock.calls.filter(([name]) => name === "Notes (2)").length;
    expect(labels.at(-1)).toBe("Notes (30)");
    expect(checks).toBeLessThanOrEqual(2);
  } finally {
    has.mockRestore();
  }
});
