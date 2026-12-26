import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { SentCopy } from "@cadenza/app-transport/api";
import { shareAgain } from "./shareAgain.ts";

const lost: SentCopy = {
  id: "sc1",
  artifact_id: "t_1",
  title: "Plan",
  audience: "public",
  host_id: "h1",
  version: 2,
  behind: 1,
  sync: "manual",
  state: "unconfirmed",
  created_at: 0,
  updated_at: 0,
};

async function asked(x: Partial<SentCopy>, as?: { as?: string }) {
  const call = vi.fn(async () => ({}));
  await shareAgain({ call } as unknown as Client, { ...lost, ...x }, as);
  return call.mock.calls;
}

describe("sharing a copy again that was not confirmed", () => {
  it("asks for the same version in the same place", async () => {
    expect(await asked({})).toEqual([["copy-publish", { params: { id: "t_1" }, body: { host_id: "h1", sync: false, version: 2 } }]]);
  });
  it("starts one that follows new versions at the latest", async () => {
    expect(await asked({ sync: "auto" })).toEqual([["copy-publish", { params: { id: "t_1" }, body: { host_id: "h1", sync: true } }]]);
  });
  it("sends to the same person through the same source, under your @name", async () => {
    expect(await asked({ audience: "person", to: "@bao" }, { as: "mai" })).toEqual([
      ["copy-send", { params: { id: "t_1" }, body: { to: "@bao", host_id: "h1", sync: false, version: 2, as: "mai" } }],
    ]);
  });
});
