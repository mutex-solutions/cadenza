// Unsent words have a place for each server that was at an address, told apart by the server's own id. Nothing moves.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { keptNow, roomAgain, roomFor } from "./test/storageRoom.ts";

const [A, B, C] = ["a", "b", "c"].map((c) => c.repeat(64)) as [string, string, string];
const NOTE = '{"scope":"home","text":"Plan"}';

/** A page of its own on this browser's storage, that signed in to the server with this id. */
async function tab(server?: string, source = "home") {
  vi.resetModules();
  const [store, w, ask] = [await import("./unsentStore.ts"), await import("./unsentWords.ts"), await import("./useAskSignOut.tsx")];
  w.noteServer(source, server);
  return { ...store, ...w, ...ask };
}
const everything = () => Object.fromEntries(Object.entries(localStorage));

/** What the version before this one finds: by the source's name alone, and only under the sign-in there is now. */
function asBefore(kind: string): string[] {
  const signIn = [localStorage.getItem("cadenza.unsent-mark/"), localStorage.getItem("cadenza.unsent-mark/home")].join("/");
  const by = /^\{"by":\["([^"]*)"\],?/;
  return Object.entries(localStorage).flatMap(([k, text]: [string, string]) => {
    if (!k.startsWith(`cadenza.unsent/home/${kind}/`)) return [];
    const [, whose = signIn] = by.exec(text) ?? [];
    return whose === signIn ? [text.replace(by, "{")] : [];
  });
}

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
});
afterEach(() => {
  vi.unstubAllGlobals();
});

it("a new server at the address finds nothing written for the one before, which has it when it is back", async () => {
  const a = await tab(A);
  a.words.keep("home", "note", "e1", NOTE);
  a.words.keep("home", "draft", "s1", "{}");
  const b = await tab(B);
  expect([b.words.all("home", "note"), b.hasUnsentNotes(), b.hasUnsaved()]).toEqual([[], false, false]);
  b.words.keep("home", "note", "e2", '{"text":"for B"}');
  const c = await tab(C);
  expect(c.words.all("home", "note")).toEqual([]);
  expect((await tab(B)).words.all("home", "note")).toEqual([["e2", '{"text":"for B"}']]);
  const back = await tab(A);
  expect([back.words.all("home", "note"), back.hasUnsentNotes(), back.hasUnsaved()]).toEqual([[["e1", NOTE]], true, true]);
});

it("a late tab writes only to its own server's place", async () => {
  const late = await tab(A);
  const mark = late.markOf("home");
  const b = await tab(B);
  late.words.keep("home", "note", "e1", NOTE);
  late.words.keep("home", "note", "e2", NOTE, late.signInAt(mark));
  expect([b.words.all("home", "note"), b.hasUnsentNotes()]).toEqual([[], false]);
  // Also when that page itself signed in to the other server since.
  late.noteServer("home", B);
  expect(late.markOf("home")).not.toBe(mark);
  expect(late.words.keep("home", "note", "e3", NOTE, late.signInAt(mark))).toBe(true);
  expect(late.words.all("home", "note")).toEqual([]);
  expect((await tab(A)).words.all("home", "note").map(([k]) => k)).toEqual(["e1", "e2", "e3"]);
});

it("a drawing of the same name replaces nothing", async () => {
  const a = await tab(A);
  a.words.keep("home", "drawing", "new", '{"title":"A"}');
  const b = await tab(B);
  expect([b.words.read("home", "drawing", "new"), b.drawingWaits("home", "new")]).toEqual([null, false]);
  b.words.keep("home", "drawing", "new", '{"title":"B"}');
  a.words.keep("home", "drawing", "new", '{"title":"A later"}');
  expect(b.words.read("home", "drawing", "new")).toBe('{"title":"B"}');
  b.words.drop("home", "drawing", "new");
  expect((await tab(A)).words.read("home", "drawing", "new")).toBe('{"title":"A later"}');
});

it("Delete at either server leaves nothing to return, and the question before it counts both servers' words", async () => {
  for (const [here, other] of [
    [A, B],
    [B, A],
  ]) {
    await tab(A);
    const o = await tab(other);
    o.words.keep("home", "drawing", "d1", "{}");
    o.words.keep("home", "form", "week", "{}");
    const h = await tab(here);
    h.words.keep("home", "drawing", "d1", "{}");
    expect(h.lostHere("Signing out")).toMatch(/2 drawings/);
    expect(h.lostHere("Signing out", "nas.example")).toBe("");
    h.forgetWords();
    expect(h.kept(h.PREFIX)).toEqual([]);
    expect((await tab(other)).words.all("home", "form")).toEqual([]);
    localStorage.clear();
  }
});

it("a full browser needs no room", async () => {
  (await tab(A)).words.keep("home", "note", "e1", NOTE);
  roomFor(keptNow());
  const b = await tab(B);
  expect(b.hasUnsentNotes()).toBe(false);
  expect(b.words.keep("home", "note", "e2", NOTE)).toBe(false);
  expect((await tab(A)).words.all("home", "note")).toEqual([["e1", NOTE]]);
});

it("a browser that is full before a server says its id keeps the words where they are, and learns the id later", async () => {
  (await tab()).words.keep("home", "note", "e1", NOTE);
  roomFor(keptNow());
  expect((await tab(A)).words.all("home", "note")).toEqual([["e1", NOTE]]);
  expect(localStorage.getItem("cadenza.server/home")).toBeNull();
  roomAgain();
  expect((await tab(A)).words.all("home", "note")).toEqual([["e1", NOTE]]);
  expect((await tab(B)).words.all("home", "note")).toEqual([]);
});

it("a browser that keeps nothing still tells the servers apart in the page that is open", async () => {
  const blocked = () => {
    throw new DOMException("blocked", "SecurityError");
  };
  vi.stubGlobal("localStorage", new Proxy({} as Storage, { get: () => blocked, ownKeys: blocked }));
  const page = await tab(A);
  const mark = page.markOf("home");
  expect([page.isAnother("home", A), page.isAnother("home", B), page.isAnother("home")]).toEqual([false, true, false]);
  page.noteServer("home", B);
  expect(page.markOf("home")).not.toBe(mark);
  expect(page.isAnother("home", B)).toBe(false);
  expect(page.words.keep("home", "note", "e1", NOTE)).toBe(false);
});

it("a server without an id changes nothing", async () => {
  const before = await tab();
  before.words.keep("home", "note", "e1", NOTE);
  const stored = everything();
  const again = await tab();
  expect([again.isAnother("home"), again.words.all("home", "note")]).toEqual([false, [["e1", NOTE]]]);
  expect(everything()).toEqual(stored);
  // Nor does one that went back to such a version.
  await tab(A);
  await tab(B);
  const older = await tab();
  older.words.keep("home", "note", "e2", '{"text":"B"}');
  expect(older.isAnother("home")).toBe(false);
  expect((await tab(B)).words.all("home", "note")).toEqual([["e2", '{"text":"B"}']]);
});

const LEFT = {
  "cadenza.unsent-mark/": "0.k3",
  "cadenza.unsent/home/note/e1": '{"by":["0.k3/"],"scope":"home","text":"Plan"}',
  "cadenza.unsent/home/form/week": '{"values":{"done":"from before sign-ins were named"}}',
  "cadenza.unsent/home/draft/s1": '{"by":["0.zz/"],"text":"of a sign-in that is over"}',
};
const found = (w: Awaited<ReturnType<typeof tab>>["words"]) => (["note", "form", "draft"] as const).map((kind) => w.all("home", kind));
const LEFT_FOUND = [[["e1", NOTE]], [["week", '{"values":{"done":"from before sign-ins were named"}}']], []];

it.each([
  ["the server says its id for the first time", [A, A]],
  ["another server is there by then, which nobody can know", [B, B]],
  ["it is the same one after another was there", [A, B, A]],
])("finds what the version before kept, when %s", async (_, ids) => {
  Object.assign(localStorage, LEFT);
  let last = await tab();
  for (const id of ids) last = await tab(id);
  expect(found(last.words)).toEqual(LEFT_FOUND);
  expect(everything()).toMatchObject(LEFT);
});

it("going back to the version before finds what was written at the first server, and loses nothing of the others", async () => {
  Object.assign(localStorage, LEFT);
  (await tab(A)).words.keep("home", "note", "e2", '{"text":"since"}');
  expect(asBefore("note")).toEqual([NOTE, '{"text":"since"}']);
  (await tab(B)).words.keep("home", "note", "e3", '{"text":"for B"}');
  expect(asBefore("note")).toEqual([NOTE, '{"text":"since"}']);
  // It writes more, and the browser is updated again.
  localStorage.setItem("cadenza.unsent/home/note/e4", '{"by":["0.k3/"],"text":"went back"}');
  expect((await tab(B)).words.all("home", "note")).toEqual([["e3", '{"text":"for B"}']]);
  expect((await tab(A)).words.all("home", "note")).toHaveLength(3);
});

it("a tab of the version before keeps its words at the server it was opened with", async () => {
  await tab(A);
  const b = await tab(B);
  localStorage.setItem("cadenza.unsent/home/note/e1", NOTE);
  expect([b.words.all("home", "note"), b.hasUnsentNotes()]).toEqual([[], false]);
  expect((await tab(A)).words.all("home", "note")).toEqual([["e1", NOTE]]);
});

it("another server at a source's address gets none of its words, the same person has them when it is back", async () => {
  const NAS = "nas.example:8443";
  const a = await tab();
  // As the version before left it.
  a.enterSource(NAS, "o_owner");
  a.words.keep(NAS, "answer", "q1", '{"text":"A"}');
  a.enterSource(NAS, "o_owner", A);
  expect(a.words.read(NAS, "answer", "q1")).toBe('{"text":"A"}');
  a.enterSource(NAS, "o_owner", B);
  expect(a.words.read(NAS, "answer", "q1")).toBeNull();
  a.words.keep(NAS, "form", "f", "{}");
  expect(a.lostHere("Signing out", NAS)).toMatch(/answer/);
  a.enterSource(NAS, "o_owner", A);
  expect(a.words.read(NAS, "answer", "q1")).toBe('{"text":"A"}');
  // Somebody else has nothing of it, at either.
  a.enterSource(NAS, "ben", B);
  a.enterSource(NAS, "ben", A);
  expect(a.kept(a.PREFIX).filter((k) => !k.endsWith("/who"))).toEqual([]);
});

it("a full browser needs no room to remember whose words wait at another source", async () => {
  const source = "nas.example";
  const a = await tab();
  a.enterSource(source, "o_owner", A);
  a.words.keep(source, "note", "e1", NOTE);
  roomFor(keptNow());
  const b = await tab();
  b.enterSource(source, "o_owner", B);
  expect(b.words.all(source, "note")).toEqual([]);
  const back = await tab();
  back.enterSource(source, "o_owner", A);
  expect(back.words.all(source, "note")).toEqual([["e1", NOTE]]);
});
