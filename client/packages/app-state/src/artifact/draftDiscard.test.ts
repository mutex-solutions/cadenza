// Discarding a draft that someone else saved meanwhile.
import { expect, it } from "vitest";
import { draftServer } from "../test/draftServer.ts";
import { DraftConflict } from "./draftTexts.ts";

const say = (body: string) => ({ title: "T", body, files: [] });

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

it.each([true, false])("discards unasked only where the server checks that nothing changed meanwhile (old: %s)", async (old) => {
  const s = draftServer(old);
  const a = await s.editor();
  await a.save(say("mine"));
  s.state.before = () => {
    for (const d of s.state.drafts.values()) Object.assign(d, { body: "theirs", revision: d.revision + 1 });
  };
  await expect(a.discard(undefined, true)).rejects.toThrow();
  expect(s.bodies()).toEqual([old ? "mine" : "theirs"]);
});
