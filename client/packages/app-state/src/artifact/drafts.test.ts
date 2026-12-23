import { ApiError, createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { describe, expect, it } from "vitest";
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
    "GET /api/v1/drafts": () => ({ body: { drafts: [{ id: "d_1", artifact_id, title: "T", updated_at: 1 }] } }),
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
