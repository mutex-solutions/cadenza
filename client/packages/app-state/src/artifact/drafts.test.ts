import { ApiError, createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { addsVersion, DraftHold } from "./drafts.ts";
import { draftServer, error, gone, type Sent } from "../test/draftServer.ts";
import { canTakeTitle, DraftConflict } from "./draftTexts.ts";

const text = { title: "T", body: "typed", files: [] };
const madeUp: unknown = expect.stringMatching(/^d_[a-z2-7]{26}$/);

/** A hold opened on d_1 (revision 1, of canvas t_1 when asked), whose saves the test answers. */
async function hold(answer: (b: Sent) => object, opts: { artifact?: boolean; discard?: object } = {}) {
  const on = { body: "one", revision: 1 };
  const saved: Sent[] = [];
  const artifact_id = opts.artifact ? "t_1" : undefined;
  const f = fakeFetch({
    "GET /api/v1/drafts": () => ({ body: { drafts: [{ id: "d_1", artifact_id, title: "T", updated_at: 1 }], revisions: true } }),
    "GET /api/v1/drafts/d_1": () => ({ body: { id: "d_1", artifact_id, title: "T", files: [], ...on } }),
    "POST /api/v1/drafts": (c) => {
      saved.push(c.body as Sent);
      return answer(c.body as Sent);
    },
    "DELETE /api/v1/drafts/d_1": () => opts.discard ?? { body: {} },
  });
  const h = new DraftHold(createClient({ fetch: f.fetch }), artifact_id);
  expect((await h.open(artifact_id ? undefined : "d_1")).text.body).toBe("one");
  return { h, saved, on, f };
}

const ok = (id: string, revision = 1) => ({ body: { id, updated_at: 1, revision } });

describe("saving a draft", () => {
  it("names the revision its text was made from, then the one it got", async () => {
    const { h, saved } = await hold((b) => ok("d_1", (b.revision ?? 0) + 1));
    await h.save(text);
    await h.save({ ...text, body: "more" });
    expect(saved.map((b) => b.revision)).toEqual([1, 2]);
  });

  it("starts a new draft of the canvas when the draft is gone", async () => {
    const { h, saved } = await hold((b) => (b.id ? gone : ok("d_2")), { artifact: true });
    await h.save(text);
    expect(h.id).toBe("d_2");
    expect(saved).toEqual([
      { id: "d_1", artifact_id: "t_1", ...text, revision: 1 },
      { new_id: madeUp, artifact_id: "t_1", ...text, revision: 0 },
    ]);
  });

  it("starts a new canvas when the canvas is gone too", async () => {
    const { h, saved } = await hold((b) => (b.id || b.artifact_id ? gone : ok("d_new")), { artifact: true });
    await h.save(text);
    expect(h.id).toBe("d_new");
    expect(saved.at(-1)).toEqual({ new_id: madeUp, ...text, revision: 0 });
    // A draft an undo brings back must not meet the new one's id.
    expect(saved.at(-1)?.new_id).not.toBe(saved.at(-2)?.new_id);
  });

  it("does not try elsewhere for any other failure", async () => {
    const { h, saved } = await hold(() => error(500, "internal"));
    await expect(h.save(text)).rejects.toMatchObject({ kind: "internal" });
    expect(saved).toHaveLength(1);
  });
});

describe("a draft changed in two places", () => {
  it("checks the live title and body again after a refused save", async () => {
    const latest = { current: text };
    const c = await hold(
      () => {
        latest.current = { ...text, title: "typing", body: "more" };
        return error(409, "conflict");
      },
      { artifact: true },
    );
    Object.assign(c.on, { title: "Renamed", revision: 2 });
    await expect(c.h.saveEditor(latest, vi.fn())).rejects.toBeInstanceOf(DraftConflict);
    expect(await c.h.settle("mine", latest.current)).toMatchObject({ title: "typing", body: "more" });
  });

  it("leaves a conflict already shown for the person to settle", async () => {
    const c = await hold(() => error(409, "conflict"), { artifact: true });
    Object.assign(c.on, { title: "Renamed", revision: 2 });
    await expect(c.h.save({ ...text, title: "Mine" })).rejects.toBeInstanceOf(DraftConflict);
    await expect(c.h.saveEditor({ current: text }, vi.fn())).rejects.toBeInstanceOf(DraftConflict);
    expect(c.saved).toHaveLength(1);
  });

  /** Someone else saved revision 2 after this hold opened revision 1. */
  async function conflicted() {
    const c = await hold((b) => (!b.id || b.revision === c.on.revision ? ok(b.id ?? "d_2", 3) : error(409, "conflict")));
    Object.assign(c.on, { body: "theirs", revision: 2 });
    await expect(c.h.save(text)).rejects.toBeInstanceOf(DraftConflict);
    expect(c.h.conflict).toBe(true);
    // It stays unsaved, without asking the server again, until the person chose.
    await expect(c.h.save(text)).rejects.toBeInstanceOf(DraftConflict);
    expect(c.saved).toHaveLength(1);
    return c;
  }

  it("keeps mine over theirs only when told to", async () => {
    const { h, saved } = await conflicted();
    expect(await h.settle("mine", text)).toBe(text);
    await h.save(text);
    expect(saved.at(-1)).toMatchObject({ id: "d_1", body: "typed", revision: 2 });
  });

  it("keeps both, mine as a new draft", async () => {
    const { h, saved } = await conflicted();
    await h.save(await h.settle("both", text));
    expect(saved.at(-1)).toEqual({ new_id: madeUp, ...text, revision: 0 });
    expect(h.id).toBe("d_2");
  });

  it("goes on from theirs", async () => {
    const { h, saved } = await conflicted();
    expect((await h.settle("theirs", text)).body).toBe("theirs");
    await h.save({ ...text, body: "theirs, and more" });
    expect(saved.at(-1)).toMatchObject({ id: "d_1", revision: 2 });
  });

  it("is no conflict when both hold the same text", async () => {
    const c = await hold(() => error(409, "conflict"));
    Object.assign(c.on, { body: "typed", revision: 2 });
    await c.h.save(text);
    expect(c.h.conflict).toBe(false);
  });

  it("asks before replacing a text that fell out of the last nineteen unanswered saves", async () => {
    // The gateway answers the first 21 saves, so each may have arrived; the last one meets the second of them.
    const c = await hold((b) => (b.body === text.body ? error(409, "conflict") : error(502, "bad_gateway")));
    for (let i = 1; i <= 21; i++) await expect(c.h.save({ ...text, body: `try ${i}` })).rejects.toMatchObject({ status: 502 });
    Object.assign(c.on, { body: "try 2", revision: 2 });
    await expect(c.h.save(text)).rejects.toBeInstanceOf(DraftConflict);
  });

  it("is no conflict when the other save was my own, its answer lost on the way", async () => {
    let lost = true;
    const c = await hold((b) => {
      if (lost) {
        lost = false;
        Object.assign(c.on, { body: b.body, revision: 2 });
        throw new TypeError("network");
      }
      return b.revision === 2 ? ok("d_1", 3) : error(409, "conflict");
    });
    await expect(c.h.save(text)).rejects.toMatchObject({ offline: true });
    await c.h.save({ ...text, body: "typed more" });
    expect(c.saved.at(-1)).toMatchObject({ body: "typed more", revision: 2 });
  });

  it("reports another refusal as it is", async () => {
    const c = await hold(() => error(409, "conflict"));
    const e: unknown = await c.h.save(text).catch((x: unknown) => x);
    expect(e).toBeInstanceOf(ApiError);
    expect(c.h.conflict).toBe(false);
  });

  it("is not discarded unseen", async () => {
    const c = await hold(() => ok("d_1", 2));
    Object.assign(c.on, { body: "theirs", revision: 2 });
    await expect(c.h.discard()).rejects.toBeInstanceOf(DraftConflict);
    expect(c.f.calls.some((x) => x.method === "DELETE")).toBe(false);
  });
});

it("discards a draft that is already gone, and reports other failures", async () => {
  await (await hold(() => gone, { discard: gone })).h.discard();
  await expect((await hold(() => gone, { discard: error(500, "internal") })).h.discard()).rejects.toThrow();
});

const say = (body: string) => ({ ...text, body });

describe("taking another title", () => {
  it.each(["T", "Mine"])("keeps typing while the first save answers (title: %s)", async (title) => {
    const latest = { current: text };
    const f = fakeFetch({
      "GET /api/v1/drafts": () => ({ body: { drafts: [], revisions: true } }),
      "GET /api/v1/threads/t_1": () => ({ body: { thread: { title: "T" }, posts: [{ seq: 1 }] } }),
      "POST /api/v1/drafts": () => {
        latest.current = { ...say("more"), title };
        return { body: { id: "d_1", revision: 1, title: "New" } };
      },
    });
    const a = new DraftHold(createClient({ fetch: f.fetch }), "t_1");
    await a.open();
    const saved = await a.saveEditor(latest, vi.fn());
    expect(saved).toEqual({ ...text, title: "New" });
    expect(latest.current).toEqual({ ...say("more"), title: title === "Mine" ? "Mine" : "New" });
    expect(f.calls.at(-1)?.body).toMatchObject({ title: "T", base_title: "T", base_version: 1 });
  });

  it("protects a title typed and already saved here", async () => {
    const s = draftServer(false);
    const a = await s.editor("t_1");
    const latest = { current: { ...text, title: "Mine" } };
    await a.saveEditor(latest, vi.fn());
    Object.assign([...s.state.drafts.values()][0]!, { title: "New", revision: 2 });
    latest.current = { ...latest.current, body: "more" };
    await expect(a.saveEditor(latest, vi.fn())).rejects.toBeInstanceOf(DraftConflict);
    expect(latest.current).toEqual({ ...say("more"), title: "Mine" });
  });

  it.each([
    ["only the title changed", "T", "T", "typed", true],
    ["title edited before the save", "Mine", "T", "typed", false],
    ["title edited during the save", "T", "Mine", "typed", false],
    ["another body", "T", "T", "more", false],
  ] as const)("%s", (_, sent, live, body, want) => {
    expect(canTakeTitle(text, { ...say(body), title: "New" }, sent, live)).toBe(want);
  });

  it("takes another device's draft title without a canvas rename", async () => {
    const s = draftServer(false);
    const a = await s.editor("t_1");
    await a.save(text);
    const b = await s.editor("t_1");
    await a.save({ ...text, title: "New" });
    const latest = { current: say("more") };
    await b.saveEditor(latest, vi.fn());
    expect(latest.current).toEqual({ ...say("more"), title: "New" });
  });

  it("discards across a title-only change even between the read and delete", async () => {
    const s = draftServer(false);
    const a = await s.editor("t_1");
    await a.save(text);
    s.state.before = () => Object.assign([...s.state.drafts.values()][0]!, { title: "New", revision: 2 });
    await a.discard();
    expect(s.bodies()).toEqual([]);
  });

  it("discards a draft whose first save lost its answer and that was renamed elsewhere", async () => {
    const s = draftServer(false);
    const a = await s.editor("t_1");
    s.state.loseAnswers = true;
    await expect(a.save(text)).rejects.toMatchObject({ offline: true });
    s.state.loseAnswers = false;
    Object.assign([...s.state.drafts.values()][0]!, { title: "New", revision: 2 });
    await a.discard();
    expect(s.bodies()).toEqual([]);
  });

  it.each(["before", "after"])("recognizes a rename %s a first save whose answer was lost", async (when) => {
    const s = draftServer(false);
    const a = await s.editor("t_1");
    s.state.loseAnswers = true;
    await expect(a.saveEditor({ current: text }, vi.fn())).rejects.toMatchObject({ offline: true });
    s.state.loseAnswers = false;
    // The first write already used the new title, or Rename advanced the revision afterwards.
    Object.assign([...s.state.drafts.values()][0]!, { title: "New", revision: when === "before" ? 1 : 2 });
    const latest = { current: say("typed more") };
    await a.saveEditor(latest, vi.fn());
    expect(latest.current).toEqual({ ...say("typed more"), title: "New" });
    expect(s.bodies()).toEqual(["typed more"]);
  });

  it("recognizes a renamed draft after the save answer was lost", async () => {
    const s = draftServer(false);
    const a = await s.editor("t_1");
    await a.save(text);
    s.state.loseAnswers = true;
    await expect(a.save(say("more"))).rejects.toMatchObject({ offline: true });
    s.state.loseAnswers = false;
    Object.assign([...s.state.drafts.values()][0]!, { title: "New", revision: 3 });
    const latest = { current: say("even more") };
    await a.saveEditor(latest, vi.fn());
    expect(latest.current).toEqual({ ...say("even more"), title: "New" });
  });
});

describe.each([false, true])("two editors (server before 0.3.2: %s)", (old) => {
  let s: ReturnType<typeof draftServer>;
  beforeEach(() => {
    s = draftServer(old);
  });

  it("asks when both began on one draft", async () => {
    await (await s.editor("t_1")).save(say("start"));
    const [a, b] = [await s.editor("t_1"), await s.editor("t_1")];
    await a.save(say("from A"));
    await expect(b.save(say("from B"))).rejects.toBeInstanceOf(DraftConflict);
    expect(s.bodies()).toEqual(["from A"]);
  });

  it("asks when both began on a canvas without a draft", async () => {
    const [a, b] = [await s.editor("t_1"), await s.editor("t_1")];
    await a.save(say("from A"));
    await expect(b.save(say("from B"))).rejects.toBeInstanceOf(DraftConflict);
    expect(s.bodies()).toEqual(["from A"]);
    await b.save(await b.settle("mine", say("from B")));
    expect(s.bodies()).toEqual(["from B"]);
  });

  it("asks when the draft was published and the canvas has a newer one", async () => {
    const a = await s.editor("t_1");
    await a.save(say("round one"));
    const b = await s.editor("t_1");
    await a.publish(say("round one"));
    await (await s.editor("t_1")).save(say("brand new work"));
    await expect(b.save(say("old tab"))).rejects.toBeInstanceOf(DraftConflict);
    expect(s.bodies()).toEqual(["brand new work"]);
    await b.save(await b.settle("both", say("old tab")));
    await b.save(say("old tab, more"));
    expect(s.bodies()).toEqual(["brand new work", "old tab, more"]);
  });

  it("does not ask about text it has seen, saved again elsewhere", async () => {
    await (await s.editor("t_1")).save(say("start"));
    const [a, b] = [await s.editor("t_1"), await s.editor("t_1")];
    await a.save(say("start"));
    await b.save(say("start, and more"));
    expect(s.bodies()).toEqual(["start, and more"]);
  });

  it("publishes nothing when another text came after the last save", async () => {
    const a = await s.editor("t_1");
    await a.save(say("from A"));
    await (await s.editor("t_1")).save(say("from B"));
    await expect(a.publish(say("from A"))).rejects.toBeInstanceOf(DraftConflict);
    await expect(a.publish(say("from A"))).rejects.toBeInstanceOf(DraftConflict);
    expect(s.state.published).toEqual([]);
    await a.save(await a.settle("mine", say("from A")));
    await a.publish(say("from A"));
    expect(s.state.published).toEqual([{ canvas: "t_1", body: "from A" }]);
  });

  it("does not discard another text", async () => {
    const a = await s.editor("t_1");
    await a.save(say("from A"));
    await (await s.editor("t_1")).save(say("from B"));
    await expect(a.discard()).rejects.toBeInstanceOf(DraftConflict);
    expect(s.bodies()).toEqual(["from B"]);
  });
});

describe.each([false, true])("lost answers (server before 0.3.2: %s)", (old) => {
  let s: ReturnType<typeof draftServer>;
  beforeEach(() => {
    s = draftServer(old);
  });

  it.each([undefined, "t_1"])(
    "repeats a first save whose answer was lost without a question or touching another draft (canvas %s)",
    async (canvas) => {
      const a = await s.editor(canvas);
      s.state.loseAnswers = true;
      await expect(a.save(say("one"))).rejects.toMatchObject({ offline: true });
      s.state.loseAnswers = false;
      s.state.down = true;
      await expect(a.save(say("one two"))).rejects.toMatchObject({ offline: true });
      s.state.down = false;
      await a.save(say("one two three"));
      // An old server can't say whose a new canvas's draft is: there it is a second one.
      expect(s.bodies()).toEqual(old && !canvas ? ["one", "one two three"] : ["one two three"]);
    },
  );

  it("knows its own text when only a later answer was lost", async () => {
    const a = await s.editor("t_1");
    await a.save(say("one"));
    s.state.down = true;
    await expect(a.save(say("one two"))).rejects.toMatchObject({ offline: true });
    s.state.down = false;
    s.state.loseAnswers = true;
    await expect(a.save(say("one two three"))).rejects.toMatchObject({ offline: true });
    s.state.loseAnswers = false;
    await a.save(say("one two three four"));
    expect(s.bodies()).toEqual(["one two three four"]);
  });

  it("does not take another new canvas for its own after a save that never arrived", async () => {
    await (await s.editor()).save(say("another canvas"));
    const a = await s.editor();
    s.state.down = true;
    await expect(a.save(say("one"))).rejects.toMatchObject({ offline: true });
    s.state.down = false;
    await a.save(say("one"));
    expect(s.bodies()).toEqual(["another canvas", "one"]);
  });

  it("never takes over another draft with the same text", async () => {
    const other = await s.editor();
    await other.save(say("same start"));
    const a = await s.editor();
    s.state.down = true;
    await expect(a.save(say("same start"))).rejects.toMatchObject({ offline: true });
    s.state.down = false;
    await a.save(say("different work"));
    expect(s.bodies()).toEqual(["same start", "different work"]);
    await a.discard();
    expect(s.bodies()).toEqual(["same start"]);
  });
});

describe.each([false, true])("a draft that is gone (server before 0.3.2: %s)", (old) => {
  let s: ReturnType<typeof draftServer>;
  let a: DraftHold;
  beforeEach(async () => {
    s = draftServer(old);
    a = await s.editor("t_1");
    await a.save(say("mine"));
  });
  const deleted = () => {
    s.state.canvas = false;
    s.state.drafts.clear();
  };

  it("stops once when the canvas went before the save, and says who can read the new one", async () => {
    deleted();
    await a.save(say("mine"));
    await expect(a.publish(say("mine"))).rejects.toThrow(/saved as a new note, not published yet.*Readable by 5 agent sessions/);
    expect(s.state.published).toEqual([]);
    expect(s.bodies()).toEqual(["mine"]);
    expect([a.canvas, a.has(say("mine"))]).toEqual([undefined, true]);
    a.told();
    await a.publish(say("mine"));
    expect(s.state.published).toEqual([{ canvas: undefined, body: "mine" }]);
  });

  it("saves the text and stops when the canvas went before the publish", async () => {
    s.state.before = deleted;
    await expect(a.publish(say("mine"))).rejects.toThrow(/new note/);
    expect(s.bodies()).toEqual(["mine"]);
    expect(s.state.published).toEqual([]);
  });

  it("knows the text is nowhere when saving it again fails", async () => {
    s.state.before = () => {
      deleted();
      s.state.down = true;
    };
    await expect(a.publish(say("mine"))).rejects.toMatchObject({ offline: true });
    expect(a.has(say("mine"))).toBe(false);
  });

  it("stops once when only the draft went, and says it is a new draft of the canvas", async () => {
    s.state.before = () => s.state.drafts.clear();
    await expect(a.publish(say("mine"))).rejects.toThrow(/new draft of this note.*Readable by 1 agent session /);
    a.told();
    await a.publish(say("mine"));
    expect(s.state.published).toEqual([{ canvas: "t_1", body: "mine" }]);
  });
});

it("hears of a version from an agent and of one you published or put back, on this canvas only", () => {
  const heard = (kind: string, thread = "t_1") => addsVersion({ seq: 1, kind, thread, at: 1 }, "t_1");
  expect([heard("post.added"), heard("artifact.published"), addsVersion(undefined, "t_1")]).toEqual([true, true, true]);
  expect([heard("draft.changed"), heard("artifact.published", "t_2")]).toEqual([false, false]);
  expect(addsVersion({ seq: 1, kind: "post.added", at: 1 }, undefined)).toBe(false);
});

describe("a version published elsewhere since the editor opened", () => {
  let s: ReturnType<typeof draftServer>;
  let a: DraftHold;
  beforeEach(async () => {
    s = draftServer(false);
    a = await s.editor("t_1");
  });
  /** Another device publishes the next version. */
  const elsewhere = async (body: string) => {
    const b = await s.editor("t_1");
    await b.save(say(body));
    await b.publish(say(body));
  };
  /** An agent's version: it goes past the drafts. */
  const elsewhereAs = (body: string) => s.state.versions.push(body);
  /** What pressing Publish does: save, then publish. */
  const press = async (h: DraftHold, body: string) => {
    await h.save(say(body));
    return h.publish(say(body));
  };

  /** What the apps do with a choice: the text it leaves is saved unless it is the other one. */
  const choose = async (h: DraftHold, choice: "both" | "mine" | "theirs", body: string) => {
    const text = await h.settle(choice, say(body));
    if (choice !== "theirs") await h.save(text);
    return text.body;
  };
  const wrote = (body: string) => () => ({ text: say(body), written: true });

  it("asks at Publish and publishes nothing, while the draft stays saved", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toThrow("Version 2 was published somewhere else. Your text is still here.");
    await expect(press(a, "WEB")).rejects.toBeInstanceOf(DraftConflict);
    await a.save(say("WEB, more"));
    expect([a.conflict, s.bodies(), s.state.versions]).toEqual([true, ["WEB, more"], ["v1", "PHONE"]]);
  });

  it("names who added the version", async () => {
    s.state.versions.push("CODEX");
    s.state.by = { kind: "agent", agent: "codex", machine: "vm-03" };
    await a.look(wrote("WEB"));
    expect(a.question).toBe("Codex on vm-03 added version 2. Your text is still here.");
    s.state.by = { kind: "owner" };
    await a.look(wrote("WEB"));
    expect(a.question).toBe("You published version 2 somewhere else. Your text is still here.");
  });

  it("publishes this text as the next version once it is chosen", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toBeInstanceOf(DraftConflict);
    await choose(a, "mine", "WEB");
    expect(a.conflict).toBe(false);
    await press(a, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB"]);
  });

  it("goes on with the other text, and this one's draft is gone", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toBeInstanceOf(DraftConflict);
    expect(await choose(a, "theirs", "WEB")).toBe("PHONE");
    expect(s.bodies()).toEqual([]);
    await press(a, "PHONE, more");
    expect(s.state.versions).toEqual(["v1", "PHONE", "PHONE, more"]);
  });

  it("keeps both: this text is a new canvas's draft, and the canvas has none left", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toBeInstanceOf(DraftConflict);
    await choose(a, "both", "WEB");
    expect([...s.state.drafts.values()]).toMatchObject([{ artifact_id: undefined, body: "WEB" }]);
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
  });

  it("keeps the canvas's draft until this text is safe in the new one", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toBeInstanceOf(DraftConflict);
    s.state.down = true;
    await expect(choose(a, "both", "WEB")).rejects.toMatchObject({ offline: true });
    expect(s.bodies()).toEqual(["WEB"]);
    s.state.down = false;
    await a.save(say("WEB"));
    expect([...s.state.drafts.values()]).toMatchObject([{ artifact_id: undefined, body: "WEB" }]);
  });

  it("does not throw away what another tab saved when the other text is chosen", async () => {
    await a.save(say("WEB"));
    elsewhereAs("CODEX");
    await a.look(wrote("WEB"));
    for (const d of s.state.drafts.values()) Object.assign(d, { body: "TAB", revision: d.revision + 1 });
    await expect(a.settle("theirs", say("WEB"))).rejects.toBeInstanceOf(DraftConflict);
    expect([a.conflict, s.bodies()]).toEqual([true, ["TAB"]]);
    expect(a.question).toMatch(/another tab/);
  });

  it("keeps asking, with this text still saved, when its draft can't be discarded", async () => {
    await a.save(say("WEB"));
    elsewhereAs("CODEX");
    await a.look(wrote("WEB"));
    s.state.refuseDiscard = true;
    await expect(a.settle("theirs", say("WEB"))).rejects.toThrow();
    expect([a.conflict, a.has(say("WEB")), s.bodies()]).toEqual([true, true, ["WEB"]]);
  });

  it("does not stop again after this text was chosen over the version its own draft became", async () => {
    await a.save(say("mine"));
    await (await s.editor("t_1")).publish(say("mine"));
    await a.look(wrote("mine, more"));
    await choose(a, "mine", "mine, more");
    await press(a, "mine, more");
    expect(s.state.versions).toEqual(["v1", "mine", "mine, more"]);
  });

  it("asks as soon as the version arrives, before Publish", async () => {
    await a.save(say("WEB"));
    elsewhereAs("CODEX");
    expect(await a.look(wrote("WEB"))).toBeUndefined();
    expect(a.conflict).toBe(true);
    await a.look(wrote("WEB"));
    elsewhereAs("CODEX 2");
    await a.look(wrote("WEB"));
    expect(await choose(a, "theirs", "WEB")).toBe("CODEX 2");
  });

  it("goes on saving from the editor while the question waits", async () => {
    elsewhereAs("CODEX");
    await a.look(wrote("WEB"));
    await a.saveEditor({ current: say("WEB, more") }, vi.fn());
    expect([a.conflict, s.bodies()]).toEqual([true, ["WEB, more"]]);
  });

  it.each([
    ["takes the canvas's new name when the person left the old one", "T", "Renamed"],
    ["keeps a name the person wrote", "Mine", "Mine"],
  ])("%s, once this text is chosen", async (_, title, want) => {
    elsewhereAs("CODEX");
    s.state.title = "Renamed";
    const mine = { ...say("WEB"), title };
    await a.look(() => ({ text: mine, written: true }));
    expect(a.question).toMatch(/^Version 2 /);
    const kept = await a.settle("mine", mine);
    await a.save(kept);
    expect(kept).toEqual({ ...mine, title: want });
    expect([...s.state.drafts.values()]).toMatchObject([{ title: want, base_version: 2 }]);
  });

  it("keeps the name of a draft from before, which the person may have written", async () => {
    const mine = { ...say("WEB"), title: "Mine" };
    await a.save(mine);
    const again = await s.editor("t_1");
    elsewhereAs("CODEX");
    await again.look(() => ({ text: mine, written: false }));
    expect(again.question).toMatch(/^Version 2 /);
    const kept = await again.settle("mine", mine);
    await again.save(kept);
    expect(kept.title).toBe("Mine");
    expect([...s.state.drafts.values()]).toMatchObject([{ title: "Mine", base_version: 2 }]);
  });

  it("shows the new version when nothing was written, and goes on from it", async () => {
    elsewhereAs("CODEX");
    const got = await a.look(() => ({ text: say("v1"), written: false }));
    expect(got).toEqual({ text: say("CODEX"), said: "Version 2 was published somewhere else. You see it now." });
    expect(a.conflict).toBe(false);
    await press(a, "CODEX, more");
    expect(s.state.versions).toEqual(["v1", "CODEX", "CODEX, more"]);
  });

  it("counts words typed while it looked", async () => {
    elsewhereAs("CODEX");
    let written = false;
    const looked = a.look(() => ({ text: say("typed"), written }));
    written = true;
    expect(await looked).toBeUndefined();
    expect(a.conflict).toBe(true);
  });

  describe("when the answer about a version comes late", () => {
    /** Holds every read of the canvas; the returned function lets the nth go, with what the canvas had when it was asked. */
    async function held() {
      const go: (() => void)[] = [];
      const client = createClient({
        fetch: async (url, init) => {
          const answer = await s.fetch(url, init);
          if (go.length < 9 && holding && String(url).includes("/threads/")) await new Promise<void>((r) => go.push(r));
          return answer;
        },
      });
      let holding = false;
      a = new DraftHold(client, "t_1");
      await a.open();
      await a.save(say("WEB"));
      holding = true;
      const ask = async (n: number) => {
        const looked = a.look(wrote("WEB"));
        await vi.waitFor(() => expect(go).toHaveLength(n));
        return () => (go[n - 1]!(), looked);
      };
      return ask;
    }

    it("keeps asking about the newest version when an older answer comes last", async () => {
      const ask = await held();
      elsewhereAs("CODEX");
      const second = await ask(1);
      elsewhereAs("CODEX 2");
      const third = await ask(2);
      await third();
      await second();
      expect(a.question).toMatch(/^Version 3 /);
      expect((await a.settle("theirs", say("WEB"))).body).toBe("CODEX 2");
    });

    it("asks nothing about the canvas this text was taken off with Keep both", async () => {
      const ask = await held();
      elsewhereAs("CODEX");
      await (
        await ask(1)
      )();
      elsewhereAs("CODEX 2");
      const late = await ask(2);
      await choose(a, "both", "WEB");
      await late();
      expect([a.conflict, a.question]).toEqual([false, undefined]);
    });

    it("asks nothing about the version this editor is publishing itself", async () => {
      await a.save(say("WEB"));
      let looked: Promise<unknown> | undefined;
      const client = createClient({
        fetch: async (url, init) => {
          const answer = await s.fetch(url, init);
          // Published, and the news is here before the answer.
          if (String(url).includes("/publish")) await (looked = a.look(wrote("WEB, typed on")));
          return answer;
        },
      });
      a = new DraftHold(client, "t_1");
      await a.open();
      await a.publish(say("WEB"));
      expect([!!looked, a.conflict]).toEqual([true, false]);
    });
  });

  it("asks nothing when the new version has the same text, or is this editor's own", async () => {
    elsewhereAs("WEB");
    await a.look(wrote("WEB"));
    expect(a.conflict).toBe(false);
    await press(a, "WEB, more");
    await a.look(wrote("WEB, more"));
    expect([a.conflict, s.state.versions]).toEqual([false, ["v1", "WEB", "WEB, more"]]);
  });

  it("asks also when the first save was lost and came late", async () => {
    s.state.down = true;
    await expect(a.save(say("WEB"))).rejects.toMatchObject({ offline: true });
    s.state.down = false;
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toBeInstanceOf(DraftConflict);
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
  });

  it("asks on another device that opens the late draft, and not after this one chose", async () => {
    await elsewhere("PHONE");
    await a.save(say("WEB"));
    await expect(press(await s.editor("t_1"), "WEB")).rejects.toBeInstanceOf(DraftConflict);
    await expect(press(a, "WEB")).rejects.toBeInstanceOf(DraftConflict);
    await choose(a, "mine", "WEB");
    await press(await s.editor("t_1"), "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB"]);
  });

  it("asks when its draft was published elsewhere and more was written since", async () => {
    await a.save(say("mine"));
    await (await s.editor("t_1")).publish(say("mine"));
    await expect(press(a, "mine, more")).rejects.toThrow(/Version 2/);
    await choose(a, "mine", "mine, more");
    await press(a, "mine, more");
    expect(s.state.versions).toEqual(["v1", "mine", "mine, more"]);
  });

  it("asks when this text replaces a draft begun on the newer version", async () => {
    await elsewhere("PHONE");
    await (await s.editor("t_1")).save(say("PHONE, more"));
    await expect(a.save(say("WEB"))).rejects.toThrow(/another tab/);
    await choose(a, "mine", "WEB");
    await expect(press(a, "WEB")).rejects.toThrow(/Version 2/);
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
  });

  it("asks when only the same text was saved in a draft begun on the newer version", async () => {
    await elsewhere("PHONE");
    await (await s.editor("t_1")).save(say("v1"));
    await a.save(say("v1"));
    await expect(press(a, "v1 WEB")).rejects.toThrow(/Version 2/);
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
  });

  it("asks again for a version published after the choice", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toBeInstanceOf(DraftConflict);
    await choose(a, "mine", "WEB");
    elsewhereAs("CODEX");
    await expect(press(a, "WEB")).rejects.toThrow(/Version 3/);
  });

  it("goes on from the version the other text was made from when that text is chosen", async () => {
    await elsewhere("PHONE");
    await (await s.editor("t_1")).save(say("PHONE, more"));
    await expect(a.save(say("WEB"))).rejects.toBeInstanceOf(DraftConflict);
    await press(a, await choose(a, "theirs", "WEB"));
    expect(s.state.versions).toEqual(["v1", "PHONE", "PHONE, more"]);
  });

  it("keeps words typed and saved while Publish was being refused", async () => {
    await elsewhere("PHONE");
    await a.save(say("WEB"));
    let typed: Promise<void> | undefined;
    s.state.before = () => (typed = a.save(say("WEB, typed on")));
    await expect(a.publish(say("WEB"))).rejects.toBeInstanceOf(DraftConflict);
    await typed;
    expect(s.bodies()).toEqual(["WEB, typed on"]);
  });

  it("keeps words saved while a publish got through in a draft of the same canvas", async () => {
    let published: () => void = () => undefined;
    let late = Promise.resolve();
    const client = createClient({
      fetch: async (url, init) => {
        if (init?.method === "POST" && !String(url).includes("/publish")) await late;
        return s.fetch(url, init);
      },
    });
    a = new DraftHold(client, "t_1");
    await a.open();
    await a.save(say("one"));
    late = new Promise((r) => (published = r));
    const typed = a.save(say("one two"));
    await a.publish(say("one"));
    published();
    await typed;
    expect([...s.state.drafts.values()]).toMatchObject([{ artifact_id: "t_1", body: "one two" }]);
  });

  describe("with a draft that doesn't say which version it was made from", () => {
    const reopened = async (...versions: string[]) => {
      s.state.drafts.clear();
      await a.save(say("OLD"));
      for (const d of s.state.drafts.values()) d.base_version = undefined;
      s.state.versions = versions;
      return s.editor("t_1");
    };

    it("asks before it publishes over any version, and keeps both when told to", async () => {
      const b = await reopened("v1", "PHONE");
      await expect(press(b, "OLD")).rejects.toThrow("This draft may be from before version 2. Your text is still here.");
      expect(s.state.versions).toEqual(["v1", "PHONE"]);
      await choose(b, "both", "OLD");
      expect([...s.state.drafts.values()]).toMatchObject([{ artifact_id: undefined, body: "OLD" }]);
    });

    it("asks when it is opened, and not again after this text was chosen", async () => {
      const b = await reopened("v1", "PHONE");
      await b.look(() => ({ text: say("OLD"), written: false }));
      expect(b.conflict).toBe(true);
      await choose(b, "mine", "OLD");
      await press(b, "OLD");
      expect(s.state.versions).toEqual(["v1", "PHONE", "OLD"]);
    });

    it("publishes nothing while the server can't say whether drafts name their version, and asks once it can", async () => {
      await reopened("v1", "PHONE");
      const real = s.fetch;
      let down = true;
      const client = createClient({
        fetch: async (url, init) =>
          down && String(url).endsWith("/api/v1/version") ? new Response("{}", { status: 503 }) : real(url, init),
      });
      const c = new DraftHold(client, "t_1");
      await c.open();
      await expect(c.publish(say("OLD"))).rejects.not.toBeInstanceOf(DraftConflict);
      expect(s.state.versions).toEqual(["v1", "PHONE"]);
      down = false;
      await expect(c.publish(say("OLD"))).rejects.toBeInstanceOf(DraftConflict);
      expect(s.state.versions).toEqual(["v1", "PHONE"]);
    });

    it("asks nothing when the canvas has one version, the draft has the same text, or the server is older", async () => {
      await press(await reopened("v1"), "OLD");
      await press(await reopened("v1", "OLD"), "OLD");
      const b = await reopened("v1", "PHONE");
      s.state.features = [];
      await press(b, "OLD");
      expect(s.state.versions).toEqual(["v1", "PHONE", "OLD"]);
    });
  });

  it("does not stop for the version this editor published itself", async () => {
    await press(a, "one");
    await press(a, "two");
    expect(s.state.versions).toEqual(["v1", "one", "two"]);
  });
});

it.each([true, false])("ends a publish that gets no answer, and asks once more only if it had arrived (arrived: %s)", async (arrived) => {
  vi.useFakeTimers();
  try {
    const s = draftServer(false);
    let silent = true;
    const client = createClient({
      fetch: async (url, init) => {
        if (!silent || !String(url).includes("/publish")) return s.fetch(url, init);
        if (arrived) await s.fetch(url, init);
        return new Promise((_, fail) => init?.signal?.addEventListener("abort", () => fail(new DOMException("", "AbortError"))));
      },
    });
    const a = new DraftHold(client, "t_1");
    await a.open();
    await a.save(say("one"));
    const publish = expect(a.publish(say("one"))).rejects.toThrow(/server didn't respond/);
    await vi.advanceTimersByTimeAsync(30_000);
    await publish;
    silent = false;
    await a.save(say("one"));
    if (arrived) await expect(a.publish(say("one"))).rejects.toThrow(/somewhere else/);
    else await a.publish(say("one"));
    expect(s.state.versions).toEqual(["v1", "one"]);
  } finally {
    vi.useRealTimers();
  }
});

it.each(["", "{"])("knows its own draft after half an answer (%s)", async (half) => {
  const s = draftServer(false);
  let cut = true;
  const client = createClient({
    fetch: async (url, init) => {
      const res = await s.fetch(url, init);
      if (init?.method !== "POST" || !cut) return res;
      cut = false;
      return new Response(half);
    },
  });
  const a = new DraftHold(client);
  await expect(a.save(say("one"))).rejects.toThrow();
  await a.save(say("one two"));
  expect(s.bodies()).toEqual(["one two"]);
});
