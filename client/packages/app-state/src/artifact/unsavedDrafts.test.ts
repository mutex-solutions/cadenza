import { createClient } from "@cadenza/app-transport";
import { expect, it } from "vitest";
import { DraftHold } from "./drafts.ts";
import { draftKey, UnsavedDrafts } from "./unsavedDrafts.ts";

const draft = (body: string) => ({ content: { title: "", body, files: [] }, error: null, hold: new DraftHold(createClient()) });

it("gives text back once, to the same person, source and canvas", () => {
  const kept = new UnsavedDrafts();
  const home = kept.owner("home");
  expect(kept.keep(home, draftKey(undefined, "t_1"), draft("one"))).toBe(true);
  expect(kept.take(kept.owner("work"), "a:t_1")).toBeUndefined();
  expect(kept.take(home, draftKey("d_1", undefined))).toBeUndefined();
  expect(kept.take(kept.owner("home"), draftKey("d_1", "t_1"))?.content.body).toBe("one");
  expect(kept.take(home, "a:t_1")).toBeUndefined();
});

it("loses neither of two texts of one canvas", () => {
  const kept = new UnsavedDrafts();
  const owner = kept.owner("home");
  kept.keep(owner, "new", draft("one"));
  kept.keep(owner, "new", draft("two"));
  expect([1, 2, 3].map(() => kept.take(owner, "new")?.content.body)).toEqual(["two", "one", undefined]);
});

it("forgets a person who left a source, and keeps the other sources' text", () => {
  const kept = new UnsavedDrafts();
  const [home, work] = [kept.owner("home"), kept.owner("work")];
  kept.keep(home, "new", draft("home"));
  kept.keep(work, "new", draft("work"));
  kept.forget("home");
  expect(kept.isHere(home)).toBe(false);
  expect(kept.keep(home, "new", draft("late"))).toBe(false);
  expect(kept.take(kept.owner("home"), "new")).toBeUndefined();
  expect(kept.size).toBe(1);
  kept.forget();
  expect(kept.size).toBe(0);
  expect(kept.isHere(work)).toBe(false);
});
