import { ApiError, createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DraftConflict, DraftHold, canTakeTitle } from "./drafts.ts";

const text = { title: "T", body: "typed", files: [] };
const error = (status: number, kind: string) => ({ status, body: { error: { kind, message: kind } } });
const gone = error(404, "not_found");
const madeUp: unknown = expect.stringMatching(/^d_[a-z2-7]{26}$/);

interface Sent {
  id?: string;
  new_id?: string;
  artifact_id?: string;
  body: string;
  revision?: number;
  base_version?: number;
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
    expect(c.h.settle("mine", latest.current)).toMatchObject({ title: "typing", body: "more" });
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
    expect(h.settle("mine", text)).toBe(text);
    await h.save(text);
    expect(saved.at(-1)).toMatchObject({ id: "d_1", body: "typed", revision: 2 });
  });

  it("keeps both, mine as a new draft", async () => {
    const { h, saved } = await conflicted();
    await h.save(h.settle("both", text));
    expect(saved.at(-1)).toEqual({ new_id: madeUp, ...text, revision: 0 });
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

type Routes = Parameters<typeof fakeFetch>[0];

const readerCounts: Routes = {
  "GET /api/v1/access": () => ({ body: { level: 4, new_readers: 5 } }),
  "GET /api/v1/artifacts/t_1/access": () => ({ body: { readers: 1 } }),
};

/** Why a server that compares versions doesn't publish: the draft was saved again, or the canvas has another version by now. */
function publishRefusal(url: string, d: Sent, version: number) {
  const query = new URL(url, "http://x").searchParams;
  const [from, base] = [query.get("revision"), query.get("base_version")];
  if (from && Number(from) !== d.revision) return error(409, "conflict");
  if (!base || !d.artifact_id || Number(base) === version) return undefined;
  return { status: 409, body: { error: { kind: "conflict", message: "newer version", artifact_id: d.artifact_id } } };
}

/** A server's drafts, checking revisions as 0.3.2 does or, when old, replacing whatever a save meets as 0.3.1 did. */
function draftServer(old: boolean) {
  const drafts = new Map<string, Sent & { title: string; revision: number }>();
  const state = {
    drafts,
    down: false,
    loseAnswers: false,
    canvas: true,
    published: [] as { canvas?: string; body: string }[],
    versions: ["v1"],
    saves: 0,
    /** What happens elsewhere just before the next discard or publish arrives. */
    before: undefined as (() => void) | undefined,
  };
  const elsewhere = () => {
    const act = state.before;
    state.before = undefined;
    act?.();
  };
  const seen = <T extends { revision: number }>({ revision, ...d }: T) => (old ? d : { ...d, revision });
  const ofCanvas = (id?: string) => (id ? [...drafts].find(([, d]) => d.artifact_id === id)?.[0] : undefined);
  const answers = (id: string): Routes => ({
    [`GET /api/v1/drafts/${id}`]: () => {
      const d = drafts.get(id);
      return d ? { body: { files: [], ...seen(d), id } } : gone;
    },
    [`DELETE /api/v1/drafts/${id}`]: (c) => {
      elsewhere();
      if (!old && Number(new URL(c.url, "http://x").searchParams.get("revision")) !== drafts.get(id)?.revision)
        return error(409, "conflict");
      return drafts.delete(id) ? { body: {} } : gone;
    },
    [`POST /api/v1/drafts/${id}/publish`]: (c) => {
      elsewhere();
      const d = drafts.get(id);
      if (!d) return gone;
      const refused = old ? undefined : publishRefusal(c.url, d, state.versions.length);
      if (refused) return refused;
      drafts.delete(id);
      state.published.push({ canvas: d.artifact_id, body: d.body });
      if (d.artifact_id) state.versions.push(d.body);
      return { body: { artifact_id: "t_1", post_id: "p", version: state.versions.length } };
    },
  });
  const routes: Routes = {
    "GET /api/v1/drafts": () => ({
      body: {
        drafts: [...drafts].map(([id, d]) => ({ id, artifact_id: d.artifact_id, title: d.title })),
        ...(old ? {} : { revisions: true }),
      },
    }),
    ...readerCounts,
    "GET /api/v1/threads/t_1": () => ({
      body: { thread: { title: "T" }, posts: state.versions.map((summary, i) => ({ seq: i + 1, summary })) },
    }),
    "POST /api/v1/drafts": (c) => {
      if (state.down) throw new TypeError("network");
      const b = c.body as Sent & { title: string };
      if (b.id ? !drafts.has(b.id) : b.artifact_id && !state.canvas) return gone;
      if (!old && !b.id && b.new_id && drafts.has(b.new_id)) return error(409, "conflict");
      const at = b.id ?? ofCanvas(b.artifact_id);
      const was = at ? drafts.get(at) : undefined;
      if (!old && b.revision !== undefined && b.revision !== (was?.revision ?? 0)) return error(409, "conflict");
      state.saves += 1;
      const id = at ?? ((!old && b.new_id) || `d_${state.saves}`);
      Object.assign(routes, answers(id));
      const revision = (was?.revision ?? 0) + 1;
      const base_version = old ? undefined : (b.base_version ?? was?.base_version);
      drafts.set(id, { ...b, artifact_id: was ? was.artifact_id : b.artifact_id, revision, base_version });
      if (state.loseAnswers) throw new TypeError("network");
      return { body: seen({ id, updated_at: 1, revision }) };
    },
  };
  const f = fakeFetch(routes);
  const editor = async (artifactId?: string, draftId?: string) => {
    const h = new DraftHold(createClient({ fetch: f.fetch }), artifactId);
    await h.open(draftId);
    return h;
  };
  return { state, editor, bodies: () => [...drafts.values()].map((d) => d.body), fetch: f.fetch };
}

const say = (body: string) => ({ ...text, body });

describe("taking another title", () => {
  it.each(["offline", "hanging"])("saves immediately but stops Publish until it can check the title: %s", async (failure) => {
    vi.useFakeTimers();
    try {
      const s = draftServer(false);
      let reads = 0;
      const client = createClient({
        fetch: async (url, init) => {
          if (String(url).includes("/threads/") && ++reads > 1) {
            if (reads > 2) return new Response(JSON.stringify({ thread: { title: "New" }, posts: [] }));
            if (failure === "offline") throw new TypeError("offline");
            return new Promise<Response>(() => undefined);
          }
          return s.fetch(url, init);
        },
      });
      const a = new DraftHold(client, "t_1");
      await a.open();
      const latest = { current: text };
      const saving = a.saveEditor(latest, vi.fn());
      await vi.advanceTimersByTimeAsync(0);
      expect([...s.state.drafts.values()]).toMatchObject([{ title: "T", body: "typed" }]);
      await vi.advanceTimersByTimeAsync(1000);
      await saving;
      latest.current = say("more");
      await a.saveEditor(latest, vi.fn());
      expect(reads).toBe(2);
      await expect(a.publish(latest.current)).rejects.toThrow(/title/);
      expect(s.state.published).toEqual([]);
      await a.saveEditor(latest, vi.fn());
      expect([...s.state.drafts.values()]).toMatchObject([{ title: "New", body: "more" }]);
      await a.publish(latest.current);
      expect(s.state.versions).toEqual(["v1", "more"]);
    } finally {
      vi.useRealTimers();
    }
  });

  it.each(["T", "Mine"])("keeps typing during the first title read (title: %s)", async (title) => {
    const s = draftServer(false);
    let reads = 0;
    const latest = { current: text };
    const client = createClient({
      fetch: async (url, init) => {
        if (String(url).includes("/threads/") && ++reads > 1) {
          latest.current = { ...say("still typing"), title };
          return new Response(JSON.stringify({ thread: { title: "New" }, posts: [{ seq: 2 }] }));
        }
        return s.fetch(url, init);
      },
    });
    const a = new DraftHold(client, "t_1");
    await a.open();
    await a.saveEditor(latest, vi.fn());
    if (title === "Mine") {
      expect(latest.current).toEqual({ ...say("still typing"), title });
      await a.saveEditor(latest, vi.fn());
    }
    expect([...s.state.drafts.values()]).toMatchObject([{ title: title === "T" ? "New" : "Mine", body: "still typing", base_version: 1 }]);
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

  it("follows the revision when a rename reached the new draft before the title read", async () => {
    const s = draftServer(false);
    const latest = { current: text };
    const client = createClient({
      fetch: async (url, init) => {
        const draft = [...s.state.drafts.values()][0];
        if (draft && String(url).includes("/threads/")) {
          Object.assign(draft, { title: "New", revision: 2 });
          latest.current = say("more");
          return new Response(JSON.stringify({ thread: { title: "New" } }));
        }
        return s.fetch(url, init);
      },
    });
    const a = new DraftHold(client, "t_1");
    await a.open();
    await a.saveEditor(latest, vi.fn());
    expect([...s.state.drafts.values()]).toMatchObject([{ title: "New", body: "more", revision: 3 }]);
    await a.publish(latest.current);
    expect(s.state.versions).toEqual(["v1", "more"]);
  });

  it("checks the title again if saving the correction failed", async () => {
    const s = draftServer(false);
    let reads = 0;
    const client = createClient({
      fetch: async (url, init) => {
        if (String(url).includes("/threads/") && ++reads > 1) {
          s.state.down = reads === 2;
          return new Response(JSON.stringify({ thread: { title: "New" } }));
        }
        return s.fetch(url, init);
      },
    });
    const a = new DraftHold(client, "t_1");
    const latest = { current: text };
    await a.open();
    await expect(a.saveEditor(latest, vi.fn())).rejects.toMatchObject({ offline: true });
    s.state.down = false;
    await a.saveEditor(latest, vi.fn());
    expect([...s.state.drafts.values()]).toMatchObject([{ title: "New", body: "typed" }]);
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

  it("keeps the newer name with Use this text after a rename between save and Publish", async () => {
    const s = draftServer(false);
    const a = await s.editor("t_1");
    await a.save(text);
    s.state.before = () => Object.assign([...s.state.drafts.values()][0]!, { title: "New", revision: 2 });
    await expect(a.publish(text)).rejects.toBeInstanceOf(DraftConflict);
    await a.save(a.settle("mine", text));
    expect([...s.state.drafts.values()][0]).toMatchObject({ title: "New", body: "typed", base_version: 1 });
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
    await expect(a.publish(say("mine"))).rejects.toThrow(/saved as a new canvas, not published yet.*Readable by 5 agent sessions/);
    expect(s.state.published).toEqual([]);
    expect(s.bodies()).toEqual(["mine"]);
    expect([a.canvas, a.has(say("mine"))]).toEqual([undefined, true]);
    a.told();
    await a.publish(say("mine"));
    expect(s.state.published).toEqual([{ canvas: undefined, body: "mine" }]);
  });

  it("saves the text and stops when the canvas went before the publish", async () => {
    s.state.before = deleted;
    await expect(a.publish(say("mine"))).rejects.toThrow(/new canvas/);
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
    await expect(a.publish(say("mine"))).rejects.toThrow(/new draft of this canvas.*Readable by 1 agent session /);
    a.told();
    await a.publish(say("mine"));
    expect(s.state.published).toEqual([{ canvas: "t_1", body: "mine" }]);
  });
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
  /** What pressing Publish does: save, then publish. */
  const press = async (h: DraftHold, body: string) => {
    await h.save(say(body));
    return h.publish(say(body));
  };

  /** The message is on the screen: what both apps do then. */
  const shown = async (h: DraftHold, body: string) => {
    if (h.told()) await h.save(say(body));
  };

  it("stops once, and publishes the text as the next version when asked again", async () => {
    await elsewhere("PHONE");
    await a.save(say("WEB"));
    await expect(press(a, "WEB")).rejects.toThrow(/published.*somewhere else.*latest version.*Readable by 1 agent session /);
    await shown(a, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
    expect([a.conflict, a.has(say("WEB"))]).toEqual([false, true]);
    await press(a, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB"]);
  });

  it("stops also when the first save was lost and came late", async () => {
    s.state.down = true;
    await expect(a.save(say("WEB"))).rejects.toMatchObject({ offline: true });
    s.state.down = false;
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toThrow(/somewhere else/);
    await shown(a, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
  });

  it("stops on another device that opens the late draft, once", async () => {
    await elsewhere("PHONE");
    await a.save(say("WEB"));
    const c = await s.editor("t_1");
    await expect(press(c, "WEB")).rejects.toThrow(/somewhere else/);
    await shown(c, "WEB");
    await press(c, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB"]);
  });

  it("is told once when its draft was published elsewhere", async () => {
    await a.save(say("mine"));
    await (await s.editor("t_1")).publish(say("mine"));
    await expect(press(a, "mine, more")).rejects.toThrow(/somewhere else/);
    await shown(a, "mine, more");
    await press(a, "mine, more");
    expect(s.state.versions).toEqual(["v1", "mine", "mine, more"]);
  });

  it("stops when this text replaces a draft begun on the newer version", async () => {
    await elsewhere("PHONE");
    await (await s.editor("t_1")).save(say("PHONE, more"));
    await expect(a.save(say("WEB"))).rejects.toBeInstanceOf(DraftConflict);
    await expect(press(a, a.settle("mine", say("WEB")).body)).rejects.toThrow(/somewhere else/);
    await shown(a, "WEB");
    await press(a, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB"]);
  });

  it("stops when only the same text was saved in a draft begun on the newer version", async () => {
    await elsewhere("PHONE");
    await (await s.editor("t_1")).save(say("v1"));
    await a.save(say("v1"));
    await expect(press(a, "v1 WEB")).rejects.toThrow(/somewhere else/);
    await shown(a, "v1 WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
    await press(a, "v1 WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "v1 WEB"]);
  });

  it("stops each of two editors that had the late draft open, once", async () => {
    await elsewhere("PHONE");
    await a.save(say("WEB"));
    const c = await s.editor("t_1");
    await expect(press(a, "WEB")).rejects.toThrow(/somewhere else/);
    await shown(a, "WEB");
    await a.save(say("WEB"));
    await expect(press(c, "WEB")).rejects.toThrow(/somewhere else/);
    await shown(c, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
    await press(c, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB"]);
  });

  it("does not stop again after leaving to look at the latest version", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toThrow(/somewhere else/);
    await shown(a, "WEB");
    await press(await s.editor("t_1"), "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB"]);
  });

  it("stops again when the editor was left before the message was on the screen", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toThrow(/somewhere else/);
    await expect(press(await s.editor("t_1"), "WEB")).rejects.toThrow(/somewhere else/);
    expect(s.state.versions).toEqual(["v1", "PHONE"]);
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

  it("stops again for a version published after the message", async () => {
    await elsewhere("PHONE");
    await expect(press(a, "WEB")).rejects.toThrow(/somewhere else/);
    await shown(a, "WEB");
    const b = await s.editor("t_1");
    await press(b, "WEB");
    await expect(press(a, "WEB, more")).rejects.toThrow(/somewhere else/);
    await shown(a, "WEB, more");
    await press(a, "WEB, more");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB", "WEB, more"]);
  });

  it("says so and keeps the text when the draft can't be saved with the new number", async () => {
    await elsewhere("PHONE");
    await a.save(say("WEB"));
    await expect(a.publish(say("WEB"))).rejects.toThrow(/somewhere else/);
    s.state.down = true;
    await expect(shown(a, "WEB")).rejects.toMatchObject({ offline: true });
    expect([s.bodies(), a.has(say("WEB"))]).toEqual([["WEB"], true]);
    s.state.down = false;
    await press(a, "WEB");
    expect(s.state.versions).toEqual(["v1", "PHONE", "WEB"]);
  });

  it("goes on from the version the other text was made from when that text is chosen", async () => {
    await elsewhere("PHONE");
    await (await s.editor("t_1")).save(say("PHONE, more"));
    await expect(a.save(say("WEB"))).rejects.toBeInstanceOf(DraftConflict);
    await press(a, a.settle("theirs", say("WEB")).body);
    expect(s.state.versions).toEqual(["v1", "PHONE", "PHONE, more"]);
  });

  it("keeps words typed and saved while Publish was being refused", async () => {
    await elsewhere("PHONE");
    await a.save(say("WEB"));
    let typed: Promise<void> | undefined;
    s.state.before = () => (typed = a.save(say("WEB, typed on")));
    await expect(a.publish(say("WEB"))).rejects.toThrow(/somewhere else/);
    await typed;
    expect(s.bodies()).toEqual(["WEB, typed on"]);
  });

  it("does not stop for the version this editor published itself", async () => {
    await press(a, "one");
    await press(a, "two");
    expect(s.state.versions).toEqual(["v1", "one", "two"]);
  });
});

it("discards nothing saved between its look and the discard", async () => {
  const s = draftServer(false);
  const a = await s.editor("t_1");
  await a.save(say("mine"));
  s.state.before = () => {
    for (const d of s.state.drafts.values()) Object.assign(d, { body: "theirs", revision: d.revision + 1 });
  };
  await expect(a.discard()).rejects.toBeInstanceOf(DraftConflict);
  expect(s.bodies()).toEqual(["theirs"]);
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
    const publish = expect(a.publish(say("one"))).rejects.toThrow(/server didn't answer/);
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
