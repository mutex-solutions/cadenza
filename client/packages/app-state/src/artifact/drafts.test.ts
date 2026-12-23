import { createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { describe, expect, it } from "vitest";
import { discardDraft, isGone, replaceOtherDraft, saveDraft } from "./drafts.ts";

const text = { title: "T", body: "typed", files: [] };
const error = (status: number, kind: string) => ({ status, body: { error: { kind, message: kind } } });

/** A client whose saves with an id, or for a canvas, answer as given; a plain save makes d_new. The library lists `drafts`. */
function client(answers: { draft?: object; canvas?: object; discard?: object; drafts?: object[] }) {
  const f = fakeFetch({
    "GET /api/v1/drafts": () => ({ body: { drafts: answers.drafts ?? [] } }),
    "POST /api/v1/drafts": (c) => {
      const b = c.body as { id?: string; artifact_id?: string };
      return (b.id ? answers.draft : b.artifact_id ? answers.canvas : undefined) ?? { body: { id: "d_new", updated_at: 1 } };
    },
    "DELETE /api/v1/drafts/d_1": () => answers.discard ?? { body: {} },
  });
  return { client: createClient({ fetch: f.fetch }), saved: () => f.calls.filter((c) => c.body).map((c) => c.body), calls: f.calls };
}

describe("saving a draft", () => {
  it("starts a new draft of the canvas when the draft is gone", async () => {
    const c = client({ draft: error(404, "not_found"), canvas: { body: { id: "d_2", updated_at: 1 } } });
    expect(await saveDraft(c.client, { draftId: "d_1", artifactId: "t_1" }, text)).toEqual({ draftId: "d_2", artifactId: "t_1" });
    expect(c.saved()).toEqual([
      { id: "d_1", artifact_id: "t_1", ...text },
      { artifact_id: "t_1", ...text },
    ]);
  });

  it("starts a new canvas when the canvas is gone too", async () => {
    const c = client({ draft: error(404, "not_found"), canvas: error(404, "not_found") });
    expect(await saveDraft(c.client, { draftId: "d_1", artifactId: "t_1" }, text)).toEqual({ draftId: "d_new" });
    expect(c.saved().at(-1)).toEqual(text);
  });

  it.each([{ draftId: "d_1", artifactId: "t_1" }, { artifactId: "t_1" }])(
    "never saves over the canvas's newer draft, also on a server that would (%o)",
    async (place) => {
      const c = client({ draft: error(404, "not_found"), drafts: [{ id: "d_9", artifact_id: "t_1" }] });
      const other = { draftId: "d_9", artifactId: "t_1" };
      expect(await saveDraft(c.client, place, text)).toEqual({ draftId: "d_new", other });
      expect(c.saved()).not.toContainEqual({ artifact_id: "t_1", ...text });
    },
  );

  it("follows a server that kept the text apart from a draft made at the same moment", async () => {
    const c = client({ canvas: { body: { id: "d_3", updated_at: 1, other_draft: "d_9" } } });
    const other = { draftId: "d_9", artifactId: "t_1" };
    const place = await saveDraft(c.client, { artifactId: "t_1" }, text);
    expect(place).toEqual({ draftId: "d_3", other });
    const again = client({ draft: { body: { id: "d_3", updated_at: 2 } } });
    expect(await saveDraft(again.client, place, text)).toEqual({ draftId: "d_3", other });
    expect(again.saved()).toEqual([{ id: "d_3", ...text }]);
  });

  it("replaces the other draft only when asked, and keeps the copy until the text is there", async () => {
    const place = { draftId: "d_1", other: { draftId: "d_9", artifactId: "t_1" } };
    const down = client({ draft: error(500, "internal") });
    await expect(replaceOtherDraft(down.client, place, text)).rejects.toMatchObject({ kind: "internal" });
    expect(down.calls.some((c) => c.method === "DELETE")).toBe(false);
    const c = client({ draft: { body: { id: "d_9", updated_at: 1 } }, discard: error(500, "internal") });
    expect(await replaceOtherDraft(c.client, place, text)).toEqual({ draftId: "d_9", artifactId: "t_1" });
    expect(c.saved()).toEqual([{ id: "d_9", artifact_id: "t_1", ...text }]);
    expect(c.calls.at(-1)?.method).toBe("DELETE");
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
