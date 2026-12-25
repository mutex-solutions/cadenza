import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { fakeDisk } from "../../test/disk";
import { KeptDrafts } from "./drafts";

const PLAN = { id: "d1", title: "Plan", updated_at: 1 };
const clientOf = (call: () => Promise<unknown>) => ({ call: vi.fn(call) }) as unknown as Client;
const lists = (...drafts: object[]) => clientOf(async () => ({ drafts }));

describe("the drafts kept on the phone", () => {
  it("are those of new canvases the source listed last, by name and time only", async () => {
    const disk = fakeDisk();
    const client = lists({ ...PLAN, client_name: "Tablet" }, { id: "d2", artifact_id: "t1", title: "Edit", updated_at: 2 });
    expect(await new KeptDrafts({ client, disk }).load()).toEqual([PLAN]);
    const after = new KeptDrafts({ client: clientOf(() => Promise.reject(new Error("offline"))), disk });
    expect(await after.kept()).toEqual([PLAN]);
    await expect(after.load()).rejects.toThrow("offline");
    expect(await after.kept()).toEqual([PLAN]);
  });

  it("are none when the file is broken or holds something else", async () => {
    for (const text of ["{half", "{}", "null", '[null, {"id": 1}]'])
      expect(await new KeptDrafts({ client: lists(), disk: fakeDisk({ "drafts.json": text }) }).kept()).toEqual([]);
  });

  it("lose one that is gone, also when an answer on its way still names it", async () => {
    const disk = fakeDisk({ "drafts.json": JSON.stringify([PLAN]) });
    const kept = new KeptDrafts({ client: lists(PLAN), disk });
    await kept.gone("d1");
    expect(await kept.kept()).toEqual([]);
    expect(await kept.load()).toEqual([]);
    expect(await new KeptDrafts({ client: lists(), disk }).kept()).toEqual([]);
  });

  it("show also on a phone that can't write", async () => {
    const disk = { ...fakeDisk(), write: () => Promise.reject(new Error("full")) };
    expect(await new KeptDrafts({ client: lists(PLAN), disk }).load()).toEqual([PLAN]);
  });
});
