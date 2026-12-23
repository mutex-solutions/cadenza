import { ApiError, createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { beforeEach, describe, expect, it } from "vitest";
import { DraftConflict, DraftHold } from "./drafts.ts";

const text = { title: "T", body: "typed", files: [] };
const error = (status: number, kind: string) => ({ status, body: { error: { kind, message: kind } } });
const gone = error(404, "not_found");

interface Sent {
  id?: string;
  artifact_id?: string;
  body: string;
  revision?: number;
}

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
      { artifact_id: "t_1", ...text, revision: 0 },
    ]);
  });

  it("starts a new canvas when the canvas is gone too", async () => {
    const { h, saved } = await hold((b) => (b.id || b.artifact_id ? gone : ok("d_new")), { artifact: true });
    await h.save(text);
    expect(h.id).toBe("d_new");
    expect(saved.at(-1)).toEqual(text);
  });

  it("does not try elsewhere for any other failure", async () => {
    const { h, saved } = await hold(() => error(500, "internal"));
    await expect(h.save(text)).rejects.toMatchObject({ kind: "internal" });
    expect(saved).toHaveLength(1);
  });
});

describe("a draft changed in two places", () => {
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
    expect(h.settle("mine", text)).toBe(text);
    await h.save(text);
    expect(saved.at(-1)).toMatchObject({ id: "d_1", body: "typed", revision: 2 });
  });

  it("keeps both, mine as a new draft", async () => {
    const { h, saved } = await conflicted();
    await h.save(h.settle("both", text));
    expect(saved.at(-1)).toEqual(text);
    expect(h.id).toBe("d_2");
  });

  it("goes on from theirs", async () => {
    const { h, saved } = await conflicted();
    expect(h.settle("theirs", text).body).toBe("theirs");
    await h.save({ ...text, body: "theirs, and more" });
    expect(saved.at(-1)).toMatchObject({ id: "d_1", revision: 2 });
  });

  it("is no conflict when both hold the same text", async () => {
    const c = await hold(() => error(409, "conflict"));
    Object.assign(c.on, { body: "typed", revision: 2 });
    await c.h.save(text);
    expect(c.h.conflict).toBe(false);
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

/** A server's drafts, checking revisions as 0.3.2 does or, when old, replacing whatever a save meets as 0.3.1 did. */
function draftServer(old: boolean) {
  const drafts = new Map<string, Sent & { title: string; revision: number }>();
  const state = { drafts, down: false, loseAnswers: false, published: [] as string[], saves: 0 };
  const seen = <T extends { revision: number }>({ revision, ...d }: T) => (old ? d : { ...d, revision });
  const ofCanvas = (id?: string) => (id ? [...drafts].find(([, d]) => d.artifact_id === id)?.[0] : undefined);
  const answers = (id: string) => ({
    [`GET /api/v1/drafts/${id}`]: () => {
      const d = drafts.get(id);
      return d ? { body: { files: [], ...seen(d), id } } : gone;
    },
    [`DELETE /api/v1/drafts/${id}`]: () => (drafts.delete(id) ? { body: {} } : gone),
    [`POST /api/v1/drafts/${id}/publish`]: (c: { url: string }) => {
      const d = drafts.get(id);
      if (!d) return gone;
      const from = new URL(c.url, "http://x").searchParams.get("revision");
      if (!old && from && Number(from) !== d.revision) return error(409, "conflict");
      drafts.delete(id);
      state.published.push(d.body);
      return { body: { artifact_id: "t_1", post_id: "p", version: 2 } };
    },
  });
  const f = fakeFetch({
    "GET /api/v1/drafts": () => ({
      body: {
        drafts: [...drafts].map(([id, d]) => ({ id, artifact_id: d.artifact_id, title: d.title })),
        ...(old ? {} : { revisions: true }),
      },
    }),
    "GET /api/v1/threads/t_1": () => ({ body: { thread: { title: "T" }, posts: [{ seq: 1, summary: "v1" }] } }),
    "POST /api/v1/drafts": (c) => {
      if (state.down) throw new TypeError("network");
      const b = c.body as Sent & { title: string };
      if (b.id && !drafts.has(b.id)) return gone;
      const at = b.id ?? ofCanvas(b.artifact_id);
      const was = at ? drafts.get(at) : undefined;
      if (!old && b.revision !== undefined && b.revision !== (was?.revision ?? 0)) return error(409, "conflict");
      state.saves += 1;
      const id = at ?? `d_${state.saves}`;
      const revision = (was?.revision ?? 0) + 1;
      drafts.set(id, { ...b, artifact_id: was ? was.artifact_id : b.artifact_id, revision });
      if (state.loseAnswers) throw new TypeError("network");
      return { body: seen({ id, updated_at: 1, revision }) };
    },
    ...Object.assign({}, ...Array.from({ length: 9 }, (_, n) => answers(`d_${n}`))),
  });
  const editor = async (artifactId?: string, draftId?: string) => {
    const h = new DraftHold(createClient({ fetch: f.fetch }), artifactId);
    await h.open(draftId);
    return h;
  };
  const bodies = () => [...drafts.values()].map((d) => d.body);
  return { state, editor, bodies };
}

const say = (body: string) => ({ ...text, body });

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
    await b.save(b.settle("mine", say("from B")));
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
    await b.save(b.settle("both", say("old tab")));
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
    await a.save(a.settle("mine", say("from A")));
    await a.publish(say("from A"));
    expect(s.state.published).toEqual(["from A"]);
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
    "repeats a first save whose answer was lost without a second draft or a question (canvas %s)",
    async (canvas) => {
      const a = await s.editor(canvas);
      s.state.loseAnswers = true;
      await expect(a.save(say("one"))).rejects.toMatchObject({ offline: true });
      s.state.loseAnswers = false;
      s.state.down = true;
      await expect(a.save(say("one two"))).rejects.toMatchObject({ offline: true });
      s.state.down = false;
      await a.save(say("one two three"));
      expect(s.bodies()).toEqual(["one two three"]);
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

  it("can save with one request only where the server refuses what it must", async () => {
    const a = await s.editor("t_1");
    expect(a.savesAtOnce).toBe(false);
    await a.save(say("one"));
    expect(a.savesAtOnce).toBe(!old);
  });
});
