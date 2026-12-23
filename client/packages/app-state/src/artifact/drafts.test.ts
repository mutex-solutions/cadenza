import { createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { describe, expect, it } from "vitest";
import { discardDraft, isGone, saveDraft } from "./drafts.ts";

const text = { title: "T", body: "typed", files: [] };
const error = (status: number, kind: string) => ({ status, body: { error: { kind, message: kind } } });

/** A client whose saves with an id, or for a canvas, answer as given; a plain save makes d_new. */
function client(answers: { draft?: object; canvas?: object; discard?: object }) {
  const f = fakeFetch({
    "POST /api/v1/drafts": (c) => {
      const b = c.body as { id?: string; artifact_id?: string };
      return (b.id ? answers.draft : b.artifact_id ? answers.canvas : undefined) ?? { body: { id: "d_new", updated_at: 1 } };
    },
    "DELETE /api/v1/drafts/d_1": () => answers.discard ?? { body: {} },
  });
  return { client: createClient({ fetch: f.fetch }), saved: () => f.calls.map((c) => c.body) };
}

describe("saving a draft", () => {
  it("starts a new draft of the canvas when the draft is gone", async () => {
    const c = client({ draft: error(404, "not_found"), canvas: { body: { id: "d_2", updated_at: 1 } } });
    expect(await saveDraft(c.client, { draftId: "d_1", artifactId: "t_1" }, text)).toBe("d_2");
    expect(c.saved()).toEqual([
      { id: "d_1", artifact_id: "t_1", ...text },
      { artifact_id: "t_1", ...text },
    ]);
  });

  it("starts a new canvas when the canvas is gone too", async () => {
    const c = client({ draft: error(404, "not_found"), canvas: error(404, "not_found") });
    expect(await saveDraft(c.client, { draftId: "d_1", artifactId: "t_1" }, text)).toBe("d_new");
    expect(c.saved().at(-1)).toEqual(text);
  });

  it("does not try elsewhere for any other failure", async () => {
    const c = client({ draft: error(500, "internal") });
    await expect(saveDraft(c.client, { draftId: "d_1" }, text)).rejects.toMatchObject({ kind: "internal" });
    expect(c.saved()).toHaveLength(1);
  });
});

it("discards a draft that is already gone, and reports other failures", async () => {
  await discardDraft(client({ discard: error(404, "not_found") }).client, "d_1");
  await expect(discardDraft(client({ discard: error(500, "internal") }).client, "d_1")).rejects.toThrow();
  expect(isGone(new Error("x"))).toBe(false);
});
