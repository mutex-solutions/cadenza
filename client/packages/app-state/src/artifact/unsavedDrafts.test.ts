import { createClient } from "@cadenza/app-transport";
import { expect, it } from "vitest";
import { DraftHold } from "./drafts.ts";
import { draftKey, UnsavedDrafts, type DraftShelf } from "./unsavedDrafts.ts";

const client = createClient();
const draft = (body: string) => ({ content: { title: "", body, files: [] }, error: null, hold: new DraftHold(client) });

/** A device's storage, which outlasts the app. room is how long a text may be. */
function device(room = Infinity) {
  const texts = new Map<string, Map<string, string>>();
  const of = (source: string) => texts.get(source) ?? texts.set(source, new Map()).get(source)!;
  const shelf: DraftShelf = {
    all: (source) => [...of(source)],
    put: (source, slot, text) => text.length <= room && !!of(source).set(slot, text),
    remove: (source, slot) => void of(source).delete(slot),
  };
  return { shelf, texts: of };
}

it("gives text back once, to the same person, source and canvas", () => {
  const kept = new UnsavedDrafts();
  const home = kept.owner("home");
  expect(kept.keep(home, draftKey(undefined, "t_1"), draft("one"))).toBe(true);
  expect(kept.take(kept.owner("work"), "a:t_1", client)).toBeUndefined();
  expect(kept.take(home, draftKey("d_1", undefined), client)).toBeUndefined();
  expect(kept.take(kept.owner("home"), draftKey("d_1", "t_1"), client)?.content.body).toBe("one");
  expect(kept.take(home, "a:t_1", client)).toBeUndefined();
});

it("loses neither of two texts of one canvas", () => {
  const kept = new UnsavedDrafts();
  const owner = kept.owner("home");
  kept.keep(owner, "new", draft("one"));
  kept.keep(owner, "new", draft("two"));
  expect([1, 2, 3].map(() => kept.take(owner, "new", client)?.content.body)).toEqual(["two", "one", undefined]);
});

it("forgets a person who left a source, and keeps the other sources' text", () => {
  const kept = new UnsavedDrafts();
  const [home, work] = [kept.owner("home"), kept.owner("work")];
  kept.keep(home, "new", draft("home"));
  kept.keep(work, "new", draft("work"));
  kept.forget("home");
  expect(kept.isHere(home)).toBe(false);
  expect(kept.keep(home, "new", draft("late"))).toBe(false);
  expect(kept.take(kept.owner("home"), "new", client)).toBeUndefined();
  expect(kept.size).toBe(1);
  kept.forget();
  expect(kept.size).toBe(0);
  expect(kept.isHere(work)).toBe(false);
});

it("gives text back after the app closed, also of an editor that never got to close, until it is saved", () => {
  const { shelf } = device();
  const before = new UnsavedDrafts(shelf);
  before.keep(before.owner("home"), "a:t_1", draft("closed"));
  before.shelve(before.owner("home"), "s1", "new", draft("still open"));
  const after = new UnsavedDrafts(shelf);
  const home = after.owner("home");
  expect(after.take(after.owner("work"), "new", client)).toBeUndefined();
  expect(after.take(home, "a:t_1", client)?.content.body).toBe("closed");
  const open = after.take(home, "new", client);
  expect(open?.content.body).toBe("still open");
  // Taken but not saved, it is there for the next start too.
  const later = new UnsavedDrafts(shelf);
  expect(later.take(later.owner("home"), "new", client)?.content.body).toBe("still open");
  after.done(home, open!.slot);
  const last = new UnsavedDrafts(shelf);
  expect(last.take(last.owner("home"), "new", client)).toBeUndefined();
});

it("does not give an open editor's text to another one", () => {
  const { shelf } = device();
  const kept = new UnsavedDrafts(shelf);
  kept.shelve(kept.owner("home"), "s1", "new", draft("still open"));
  expect(kept.take(kept.owner("home"), "new", client)).toBeUndefined();
  const elsewhere = new UnsavedDrafts({ ...shelf, busy: (_, slot) => slot === "s1" });
  expect(elsewhere.take(elsewhere.owner("home"), "new", client)).toBeUndefined();
});

it("lets go of a text another page has saved", () => {
  const { shelf, texts } = device();
  const kept = new UnsavedDrafts(shelf);
  kept.keep(kept.owner("home"), "new", draft("one"));
  texts("home").clear();
  expect(kept.take(kept.owner("home"), "new", client)).toBeUndefined();
});

it("puts nothing on the device for someone who left", () => {
  const { shelf, texts } = device();
  const kept = new UnsavedDrafts(shelf);
  const ana = kept.owner("home");
  kept.forget("home");
  expect(kept.shelve(ana, "s1", "new", draft("late"))).toBe(false);
  expect(kept.keep(ana, "new", draft("late"))).toBe(false);
  expect(texts("home").size).toBe(0);
});

it("keeps the text alone when there is no room for more, and in memory when there is none at all", () => {
  const long = "x".repeat(500);
  const seen = DraftHold.from(client, { newId: "d_a", seen: { title: "", body: long, files: [] } });
  const tight = device(900);
  const kept = new UnsavedDrafts(tight.shelf);
  kept.keep(kept.owner("home"), "new", { ...draft(long), hold: seen });
  expect(kept.isShelved(kept.owner("home"), [...tight.texts("home").keys()][0]!)).toBe(true);
  const full = new UnsavedDrafts(device(0).shelf);
  expect(full.keep(full.owner("home"), "new", draft("one"))).toBe(true);
  expect(full.take(full.owner("home"), "new", client)?.content.body).toBe("one");
});

it("passes over what it can't read", () => {
  const { shelf, texts } = device();
  texts("home")
    .set("a", "{cut")
    .set("b", JSON.stringify({ v: 2, key: "new" }))
    .set("c", "null");
  const kept = new UnsavedDrafts(shelf);
  expect(kept.take(kept.owner("home"), "new", client)).toBeUndefined();
});

it("gives the newest text once the page that typed it lets go of it", () => {
  const { shelf } = device();
  let busy = true;
  const typing = new UnsavedDrafts(shelf);
  const next = new UnsavedDrafts({ ...shelf, busy: () => busy });
  typing.shelve(typing.owner("home"), "s1", "new", draft("first"));
  expect(next.take(next.owner("home"), "new", client)).toBeUndefined();
  typing.keep(typing.owner("home"), "new", draft("last"), "s1");
  busy = false;
  expect(next.take(next.owner("home"), "new", client)?.content.body).toBe("last");
});

it("gives nothing to whoever was there before", () => {
  const { shelf } = device();
  const kept = new UnsavedDrafts(shelf);
  const ana = kept.owner("home");
  kept.forget("home");
  kept.shelve(kept.owner("home"), "s1", "new", draft("Ben's"));
  expect(kept.waiting(ana, client)).toEqual([]);
});

it("counts the canvases with text that is not saved, open or closed, each once", () => {
  const { shelf, texts } = device();
  const kept = new UnsavedDrafts(shelf);
  const home = kept.owner("home");
  expect(kept.count("home")).toBe(0);
  kept.shelve(home, "s1", "a:t_1", draft("one tab"));
  kept.shelve(home, "s2", "a:t_1", draft("another tab"));
  kept.keep(home, "new", draft("a new one"));
  kept.keep(home, "new", draft("another new one"));
  texts("home").set("bad", "{cut");
  expect(kept.count("home")).toBe(3);
  expect(kept.count("work")).toBe(0);
  // One that another page saved is off the device.
  texts("home").clear();
  expect(kept.count("home")).toBe(0);
  const full = new UnsavedDrafts(device(0).shelf);
  full.keep(full.owner("home"), "new", draft("no room for it"));
  expect(full.count("home")).toBe(1);
});

it("counts no new canvas that was emptied again, but one that was saved before", () => {
  const { shelf } = device();
  const kept = new UnsavedDrafts(shelf);
  const home = kept.owner("home");
  kept.shelve(home, "s1", "new", draft(" "));
  expect(kept.count("home")).toBe(0);
  kept.shelve(home, "s2", "d:d_1", draft(""));
  expect(kept.count("home")).toBe(1);
  const full = new UnsavedDrafts(device(0).shelf);
  full.keep(full.owner("home"), "new", draft(""));
  expect(full.count("home")).toBe(0);
});
