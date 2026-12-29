import type { Client } from "@cadenza/app-transport";
import { expect, it } from "vitest";
import { discardDraft } from "./discardDraft.ts";

it.each([
  ["the canvas that stays", { artifact_id: "t_1" }, { left: "something", canvas: "t_1" }],
  ["that nothing stays", { artifact_id: "" }, { left: "nothing" }],
  ["nothing of it, as a server before 0.3.8", {}, { left: "unknown" }],
])("deleting a draft tells what is left when the server says %s", async (_, answer, left) => {
  const client = { call: async () => answer } as unknown as Client;
  expect(await discardDraft(client, "d_1", 1)).toEqual(left);
});
