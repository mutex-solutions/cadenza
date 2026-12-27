// Rename and Delete from a draft's row, on a server that saves canvases by itself and on an older one.
import { createClient } from "@cadenza/app-transport";
import { describe, expect, it } from "vitest";
import { noteServer, type Call } from "../test/noteServer.ts";
import { deleteDraft, renameDraft } from "./draftRow.ts";

const random = (n: number) => new Uint8Array(n);

async function server(live: boolean, extra?: (c: Call) => { status?: number; body?: unknown } | undefined) {
  const s = noteServer(extra);
  const client = createClient({ fetch: s.fetch });
  const save = (body: object) => client.call("draft-save", { body: { files: [], ...(live && { live }), ...body } as never });
  await save({ new_id: "d1", title: "Plan", body: "words" });
  const row = (await client.call("drafts")).drafts[0]!;
  return { s, client, save, row };
}

describe.each([true, false])("a draft's row (saves by itself: %s)", (live) => {
  it("is deleted, and Undo brings the same text back", async () => {
    const { s, client, row } = await server(live);
    const out = await deleteDraft(client, row, random);
    expect(s.drafts.size).toBe(0);
    expect(await out.undo?.()).toBe(live ? "“Plan” is back, for only you" : "“Plan” is back");
    expect([...s.drafts.values()]).toMatchObject([{ title: "Plan", body: "words", live, only_you: live }]);
  });

  it("is renamed and keeps its text", async () => {
    const { s, client, row } = await server(live);
    const named = await renameDraft(client, row, "Better");
    expect(s.drafts.get("d1")).toMatchObject({ title: "Better", body: "words", live });
    await renameDraft(client, named, "Plan");
    expect(s.drafts.get("d1")?.title).toBe("Plan");
  });

  it("stays as it is when somebody wrote in it since it was listed", async () => {
    const { s, client, save, row } = await server(live);
    await save({ id: "d1", title: "Plan", body: "newer", revision: 1 });
    await expect(deleteDraft(client, row, random)).rejects.toThrow("written in just now");
    await expect(renameDraft(client, row, "Better")).rejects.toThrow("written in just now");
    expect(s.drafts.get("d1")).toMatchObject({ title: "Plan", body: "newer" });
  });
});

it("stays when somebody writes between the look and the Delete", async () => {
  let look = () => {};
  const { s, client, row } = await server(true, (c) => {
    if (c.method === "DELETE") look();
    return undefined;
  });
  look = () => void (s.drafts.get("d1")!.revision += 1);
  await expect(deleteDraft(client, row, random)).rejects.toThrow("written in just now");
  expect(s.drafts.size).toBe(1);
});

it("sends one with versions by now to its own row", async () => {
  const { s, client, row } = await server(true);
  s.drafts.get("d1")!.artifact_id = "t_1";
  await expect(deleteDraft(client, row, random)).rejects.toThrow("in your library by now");
  expect(s.drafts.size).toBe(1);
});

it("makes one draft of an Undo that is tried again after a lost answer", async () => {
  const { s, client, row } = await server(true);
  const { undo } = await deleteDraft(client, row, random);
  s.state.loseAnswer = true;
  await expect(undo?.()).rejects.toThrow();
  await undo?.();
  expect(s.drafts.size).toBe(1);
});
