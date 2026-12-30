// A page at New note that is loaded again: it goes on with the note it was writing, wherever its words are by then.
import { createClient } from "@cadenza/app-transport";
import { noteServer } from "@cadenza/app-state/test/notes";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { unsentNotes } from "../../../app/keptNotes.ts";
import { forgetWords } from "../../../app/unsentWords.ts";
import { sendUnsentNotes, type KeptNote } from "./noteSending.ts";
import { NoteSession, SAVE_AFTER_MS } from "./noteSession.ts";
import { startNote } from "./noteStart.ts";
import { paper } from "./test/paper.ts";

let server = noteServer();
let away = false;
const fetch: typeof globalThis.fetch = async (input, init) => {
  if (away) throw new TypeError("cut");
  return server.fetch(input, init);
};
const client = createClient({ fetch });

/** navigator.locks of one browser: a request waits for its turn, or not. */
function tabLocks() {
  const held = new Map<string, Promise<unknown>>();
  const request = async (
    name: string,
    how: { ifAvailable?: boolean; signal?: AbortSignal },
    f: (lock: object | null) => Promise<unknown>,
  ) => {
    if (held.has(name) && how.ifAvailable) return f(null);
    const enough = new Promise((_, no) => how.signal?.addEventListener("abort", () => no(new Error("enough"))));
    while (held.has(name)) await Promise.race([held.get(name), enough]);
    const work = f({ name });
    held.set(name, work);
    return work.finally(() => held.delete(name));
  };
  vi.stubGlobal("navigator", { locks: { request } });
}

beforeEach(() => {
  vi.useFakeTimers();
  forgetWords();
  server = noteServer();
  away = false;
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const show = () => undefined;
const settle = () => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);

/** A tab at New note, with these words typed while the server is away. */
async function written(words: string) {
  const start = await startNote(client, "home", {});
  const page = paper("\n");
  const session = new NoteSession({ scope: "home", paper: page, show }, start);
  away = true;
  page.value = words;
  session.changed();
  await settle();
  return { session, newId: start.hold.ownId };
}

/** What the page shows when it is loaded again. */
async function again(newId: string) {
  const start = await startNote(client, "home", { newId });
  const page = paper(`${start.text.title}\n${start.text.body}`);
  const session = new NoteSession({ scope: "home", paper: page, show }, start);
  await settle();
  return { page, session, start };
}
const notes = () => [...server.drafts.values()].map((d) => d.body);

it("opens the note whose words are still kept here, and saves it once", async () => {
  tabLocks();
  const { session, newId } = await written("Plan\nfirst words");
  session.close();
  away = false;
  const { page } = await again(newId);
  expect(page.value).toBe("Plan\nfirst words");
  expect(notes()).toEqual(["first words"]);
  expect(unsentNotes<KeptNote>("home")).toEqual([]);
});

it("opens the note when the app has sent its words before the page asked", async () => {
  tabLocks();
  const { session, newId } = await written("Plan\nfirst words");
  session.close();
  await vi.advanceTimersByTimeAsync(0);
  away = false;
  void sendUnsentNotes(client, "home");
  const { page } = await again(newId);
  expect(page.value).toBe("Plan\nfirst words");
});

it("waits for another tab that is sending the words just now", async () => {
  tabLocks();
  const { session, newId } = await written("Plan\nfirst words");
  session.close();
  await vi.advanceTimersByTimeAsync(0);
  const [kept] = unsentNotes<KeptNote>("home");
  let sent = () => undefined as void;
  void navigator.locks.request(`cadenza.note.${kept?.editor}`, {}, () => new Promise<void>((done) => (sent = done)));
  away = false;
  const opened = again(newId);
  await vi.advanceTimersByTimeAsync(1000);
  sent();
  await settle();
  expect((await opened).page.value).toBe("Plan\nfirst words");
});

it("leaves the words to a tab that goes on writing them, and opens an empty note", async () => {
  tabLocks();
  const { newId } = await written("Plan\nfirst words");
  const opened = again(newId);
  // Its own server answers that there is no such note yet.
  away = false;
  server = noteServer(({ method }) => (method === "POST" ? { status: 503, body: {} } : undefined));
  await vi.advanceTimersByTimeAsync(5000);
  expect((await opened).page.value).toBe("\n");
  expect(unsentNotes<KeptNote>("home").map(({ entry }) => entry.kept.text.body)).toEqual(["first words"]);
});

it("opens without locks, as over plain HTTP, also in two tabs, and no word is lost", async () => {
  vi.stubGlobal("navigator", {});
  const { session, newId } = await written("Plan\nfirst words");
  session.close();
  away = false;
  const [a, b] = await Promise.all([again(newId), again(newId)]);
  for (const { page } of [a, b]) expect(page.value).toContain("first words");
  expect(notes().join()).toContain("first words");
});

it("opens an empty note when the one it had was deleted", async () => {
  tabLocks();
  expect((await again("d_gone")).page.value).toBe("\n");
});
