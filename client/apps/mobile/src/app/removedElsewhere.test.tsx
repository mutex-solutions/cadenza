// Another device removes a source and settings sync brings that here: what was written for it and not sent stays.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { DraftHold } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import { forgetUnsavedCanvases, unsavedCanvases, unsavedOnPhone } from "../features/canvas/unsavedCanvases";
import { openNotes } from "../features/note/openNotes";
import { somethingWaits } from "../features/sources/waitingHere";
import type { LookPrefs } from "../lib/palette";
import type { SecureStoreLike } from "../lib/session";
import { NoteSession } from "../lib/notes/session";
import type { NoteLink } from "../lib/notes/sessionState";
import { Notes } from "../lib/notes/store";
import { createSourceStore, type SourceToken } from "../lib/sourceStore";
import { accountKey, unsentKey } from "../lib/storeKeys";
import { unsent } from "../lib/unsent";
import { fakeDisk } from "../test/disk";
import { memoryDisk } from "../test/noteDisk";
import { noteMocks } from "../test/noteMocks";
import { phoneRecent } from "./recent";
import { useForgetPeople } from "./useForgetPeople";
import { useSettingsSync } from "./useSettingsSync";
import { useSources } from "./useSources";

type Mocks = typeof import("../test/noteMocks");
jest.mock("../features/note/notes", () => jest.requireActual<Mocks>("../test/noteMocks").notesModule);
jest.mock("../native/secureStore", () => jest.requireActual<Mocks>("../test/noteMocks").secureStoreModule);
jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
const WORK = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };
const LAB = { id: "lab.example", name: "Lab", url: "https://lab.example", addedAt: 2 };
const ana: SourceToken = { kind: "password", token: "ana" };
const look = { style: "studio", scheme: "ink", font: "geist", textSize: "m" } as unknown as LookPrefs;

type Doc = Record<string, { v: unknown; t: number; by?: string }>;

beforeEach(() => noteMocks.reset());
afterEach(async () => {
  jest.restoreAllMocks();
  await Promise.all([HOME, WORK, LAB].flatMap((s) => [unsent.forget(s.id), forgetUnsavedCanvases(s.id)]));
});

/** A phone signed in to three sources, syncing its list through Home. */
async function phone() {
  const doc: Doc = {};
  /** What the servers do on a sign-out, if anything. */
  const server: { doc: Doc; onLogout?: () => void; hold?: (path: string, host: string) => Promise<void> | undefined } = { doc };
  let account = "ana";
  jest.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const path = new URL(String(input)).pathname.replace("/api/v1", "");
    await server.hold?.(path, new URL(String(input)).host);
    if (path === "/me") return Response.json({ owner_id: account });
    if (path === "/version") return Response.json({ mode: "public" });
    if (path === "/auth/logout") {
      server.onLogout?.();
      return new Response(null, { status: 204 });
    }
    if (path === "/settings-sync/sources") {
      const sent = init?.body ? (JSON.parse(String(init.body)) as { settings: Doc }).settings : {};
      for (const [k, v] of Object.entries(sent)) if (!doc[k] || v.t > doc[k].t) doc[k] = v;
      return Response.json({ settings: doc });
    }
    throw new TypeError("no network");
  });
  const secure: SecureStoreLike = {
    getItemAsync: async (k) => noteMocks.flags.get(k) ?? null,
    setItemAsync: async (k, v) => void noteMocks.flags.set(k, v),
    deleteItemAsync: async (k) => void noteMocks.flags.delete(k),
  };
  const store = createSourceStore(secure);
  await store.saveSources([HOME, WORK, LAB]);
  for (const s of [HOME, WORK, LAB]) {
    await store.setToken(s.id, ana);
    await store.signedInAs(s.id, "ana", false);
  }
  const disk = fakeDisk();
  const diskOf = () => disk;
  const recent = phoneRecent(secure);
  const kept = jest.fn();
  const removed = jest.fn();
  const on = { waits: somethingWaits, kept, removed };
  const { result, rerender } = await renderHook(
    ({ ready }: { ready: boolean }) => {
      const sources = useSources(store, diskOf, on);
      useForgetPeople(store, sources.conns, recent);
      const sync = useSettingsSync({ appearance: "light", setAppearance: () => undefined, look, setLook: () => undefined, sources, ready });
      return { sources, sync };
    },
    { initialProps: { ready: true } },
  );
  await waitFor(() => expect(result.current.sources.list).toHaveLength(3));
  await act(async () => void (await result.current.sync.turnOn(HOME.url, ["sources"])));
  await act(() => result.current.sync.syncNow());
  let later = Date.now();
  const elsewhere = (id: string, v: unknown) => (doc[id] = { v, t: (later += 60_000), by: "laptop" });
  return {
    result,
    kept,
    removed,
    server,
    store,
    setReady: (ready: boolean) => rerender({ ready }),
    signsInAs: (who: string) => (account = who),
    /** Another device changes a source, and this phone hears of it. */
    elsewhere,
    removedElsewhere: async (...ids: string[]) => {
      for (const id of ids) elsewhere(id, { removed: true });
      await act(() => result.current.sync.syncNow());
    },
    sync: () => act(() => result.current.sync.syncNow()),
    ids: () => (result.current.sources.list ?? []).map((s) => s.id),
    marked: () => (result.current.sources.list ?? []).filter((s) => s.removedElsewhere).map((s) => s.id),
  };
}

const canvas = () => ({ content: { title: "", body: "Half a plan", files: [] }, error: null, hold: new DraftHold(createClient()) });
const note = { key: "n1", text: { title: "Idea", body: "typed on a train", files: [] }, updatedAt: 1, unsent: true };

it.each([
  ["an answer", () => unsent.keep(WORK.id, "q_1", { note: "Monday" }), async () => unsent.read(WORK.id, "q_1").note, "Monday"],
  [
    "a queued answer",
    () => unsent.keep(WORK.id, "q_1", { choice: "Red", queued: "1" }),
    async () => unsent.read(WORK.id, "q_1").choice,
    "Red",
  ],
  [
    "a comment",
    () => unsent.keep(WORK.id, "p_1.comment", { text: "Shorter" }),
    async () => unsent.read(WORK.id, "p_1.comment").text,
    "Shorter",
  ],
  [
    "canvas text",
    () => unsavedCanvases.keep(unsavedCanvases.owner(WORK.id), "new", canvas()),
    async () => unsavedOnPhone(WORK.id)[0],
    "Half a plan",
  ],
  [
    "a note",
    () => noteMocks.notes.of(WORK.id).put(note),
    async () => (await noteMocks.notes.of(WORK.id).get("n1"))?.text.body,
    "typed on a train",
  ],
])("keeps a source another device removed while %s was not sent", async (_what, write, read, words) => {
  const p = await phone();
  await write();
  await p.removedElsewhere(WORK.id);
  expect(await read()).toBe(words);
  expect(p.ids()).toContain(WORK.id);
  expect(p.marked()).toEqual([WORK.id]);
  // Still signed in, so that they can be sent.
  expect(p.result.current.sources.conns[WORK.id]?.signedIn).toBe(true);
  expect(p.kept.mock.calls).toEqual([["Work", WORK.id]]);
});

it("removes a source another device removed at once when nothing waits for it", async () => {
  const p = await phone();
  unsent.keep(LAB.id, "q_1", { note: "another source's" });
  await p.removedElsewhere(WORK.id);
  expect(p.ids()).toEqual([HOME.id, LAB.id]);
  expect(p.kept).not.toHaveBeenCalled();
  expect(p.removed.mock.calls).toEqual([[WORK.id, "Work"]]);
});

it("removes a kept source once what waited was sent, says it was kept only once, and brings it back nowhere", async () => {
  const p = await phone();
  unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id);
  await act(() => p.result.current.sources.rename(WORK.id, "Office"));
  await p.sync();
  expect(p.marked()).toEqual([WORK.id]);
  expect(p.server.doc[WORK.id]?.v).toEqual({ removed: true });
  unsent.keep(WORK.id, "q_1", {});
  await p.sync();
  expect(p.ids()).toEqual([HOME.id, LAB.id]);
  expect(p.kept).toHaveBeenCalledTimes(1);
  expect(p.server.doc[WORK.id]?.v).toEqual({ removed: true });
});

it("still knows after the app closed that the source was removed elsewhere", async () => {
  const p = await phone();
  unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id);
  expect((await p.store.load()).sources.filter((s) => s.removedElsewhere).map((s) => s.id)).toEqual([WORK.id]);
});

it("takes several removals in one sync, each for itself", async () => {
  const p = await phone();
  unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id, LAB.id);
  expect(p.ids()).toEqual([HOME.id, WORK.id]);
  expect(p.marked()).toEqual([WORK.id]);
});

it("brings none of several removed sources back", async () => {
  const p = await phone();
  await p.removedElsewhere(WORK.id, LAB.id);
  expect(p.ids()).toEqual([HOME.id]);
});

it("keeps what was written while the source was being signed out", async () => {
  const p = await phone();
  p.server.onLogout = () => unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id);
  expect(unsent.read(WORK.id, "q_1").note).toBe("Monday");
  expect(p.marked()).toEqual([WORK.id]);
  expect(p.result.current.sources.conns[WORK.id]?.signedIn).toBe(false);
});

it("removes nothing before the words from before the app closed are back", async () => {
  const p = await phone();
  await p.setReady(false);
  await p.removedElsewhere(WORK.id);
  expect(p.ids()).toContain(WORK.id);
  unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.setReady(true);
  await p.sync();
  expect(p.marked()).toEqual([WORK.id]);
});

it("is an ordinary source again when another device adds it back", async () => {
  const p = await phone();
  unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id);
  p.elsewhere(WORK.id, { url: WORK.url, name: "Work" });
  await p.sync();
  expect(p.marked()).toEqual([]);
  expect(unsent.read(WORK.id, "q_1").note).toBe("Monday");
  unsent.keep(WORK.id, "q_1", {});
  await p.sync();
  expect(p.ids()).toContain(WORK.id);
});

it("is an ordinary source again, on every device, when the person signs in to it", async () => {
  const p = await phone();
  unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id);
  await act(async () => void (await p.result.current.sources.add(WORK.url, ana)));
  expect(unsent.read(WORK.id, "q_1").note).toBe("Monday");
  expect(p.marked()).toEqual([]);
  await p.sync();
  expect(p.server.doc[WORK.id]?.v).toEqual({ url: WORK.url, name: "Work" });
});

it("signing out to sign in again keeps the notes for the same person only", async () => {
  const p = await phone();
  await noteMocks.notes.of(WORK.id).put(note);
  await act(() => p.result.current.sources.signOut(WORK.id, true));
  expect(await noteMocks.notes.of(WORK.id).get("n1")).toBeDefined();
  p.signsInAs("ben");
  await act(async () => void (await p.result.current.sources.add(WORK.url, { kind: "password", token: "ben" })));
  expect(await noteMocks.notes.of(WORK.id).get("n1")).toBeUndefined();
});

/** A door that stays shut until it is opened, and says when somebody stands before it. */
function door() {
  let open = () => {};
  let came = () => {};
  const shut = new Promise<void>((r) => (open = r));
  const there = new Promise<void>((r) => (came = r));
  return { open, there, wait: () => (came(), shut) };
}

/** Work is marked, signed out (it was, while its last words were written), and "Monday" waits for it. */
async function keptSignedOut() {
  const p = await phone();
  p.server.onLogout = () => unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id);
  p.server.onLogout = undefined;
  expect(p.marked()).toEqual([WORK.id]);
  expect(p.result.current.sources.conns[WORK.id]?.signedIn).toBe(false);
  return p;
}

it("takes a source back on every device when the person signs in to it while a sync is on its way", async () => {
  const p = await keptSignedOut();
  const sync = door();
  p.server.hold = (path) => (path === "/settings-sync/sources" ? sync.wait() : undefined);
  await act(async () => {
    // The browser of the sign-in closes: the app is in front again, which starts a sync.
    const round = p.result.current.sync.syncNow();
    await sync.there;
    const signIn = p.result.current.sources.add(WORK.url, ana);
    for (let i = 0; i < 20; i++) await new Promise<void>((r) => setImmediate(() => r()));
    p.server.hold = undefined;
    sync.open();
    await Promise.all([round, signIn]);
  });
  await p.sync();
  expect(p.marked()).toEqual([]);
  expect(p.server.doc[WORK.id]?.v).toEqual({ url: WORK.url, name: "Work" });
});

it("keeps a removal that sync brings while the person signs in to another source", async () => {
  const p = await phone();
  const me = door();
  p.elsewhere(LAB.id, { removed: true });
  p.server.hold = (path, host) => (path === "/me" && host === WORK.id ? me.wait() : undefined);
  await act(async () => {
    const signIn = p.result.current.sources.add(WORK.url, ana);
    await me.there;
    await p.result.current.sync.syncNow();
    p.server.hold = undefined;
    me.open();
    await signIn;
  });
  expect(p.ids()).toEqual([HOME.id, WORK.id]);
  await p.sync();
  expect(p.server.doc[LAB.id]?.v).toEqual({ removed: true });
});

it("does not remove it again from the other devices when sync is turned off and on here", async () => {
  const p = await phone();
  unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id);
  await act(async () => p.result.current.sync.setChoice({ ...p.result.current.sync.choice, on: false }));
  p.server.doc[WORK.id] = { v: { url: WORK.url, name: "Work" }, t: (p.server.doc[WORK.id]?.t ?? 0) + 60_000, by: "laptop" };
  jest.spyOn(Date, "now").mockReturnValue((p.server.doc[WORK.id]?.t ?? 0) + 1000);
  await act(async () => void (await p.result.current.sync.turnOn(HOME.url, ["sources"])));
  await p.sync();
  expect(p.server.doc[WORK.id]?.v).toEqual({ url: WORK.url, name: "Work" });
  expect(p.marked()).toEqual([]);
});

/** Signing in ends while the sync has asked and not heard yet that Work was removed. */
it("takes a source back on every device when the sign-in ends while its first removal is on its way", async () => {
  const p = await phone();
  const sync = door();
  p.elsewhere(WORK.id, { removed: true });
  p.server.hold = (path) => (path === "/settings-sync/sources" ? sync.wait() : undefined);
  await act(async () => {
    const round = p.result.current.sync.syncNow();
    await sync.there;
    await p.result.current.sources.add(WORK.url, ana);
    p.server.hold = undefined;
    sync.open();
    await round;
  });
  expect(p.marked()).toEqual([]);
  expect(p.result.current.sources.conns[WORK.id]?.signedIn).toBe(true);
  await p.sync();
  expect(p.server.doc[WORK.id]?.v).toEqual({ url: WORK.url, name: "Work" });
  expect(p.ids()).toContain(WORK.id);
});

it("does not clean up a source that was taken back while the sync asked", async () => {
  const p = await phone();
  unsent.keep(WORK.id, "q_1", { note: "Monday" });
  await p.removedElsewhere(WORK.id);
  unsent.keep(WORK.id, "q_1", {});
  p.server.hold = async (path) => {
    if (path !== "/settings-sync/sources") return;
    p.server.hold = undefined;
    await p.result.current.sources.add(WORK.url, ana);
  };
  await p.sync();
  expect(p.ids()).toContain(WORK.id);
  expect(p.marked()).toEqual([]);
  expect(p.result.current.sources.conns[WORK.id]?.signedIn).toBe(true);
});

it("keeps a source while a note of it is open, with what was typed and not written down yet", async () => {
  const p = await phone();
  const store = noteMocks.notes.of(WORK.id);
  const link = {
    open: async () => ({ text: { ...note.text, body: "old" }, version: 1 }),
    save: () => Promise.reject(new Error("offline")),
    snapshot: () => ({}),
  } as unknown as NoteLink;
  const session = new NoteSession({
    store,
    key: "n1",
    link,
    now: () => 42,
    setTimer: () => 1,
    clearTimer: () => undefined,
    onChange: () => undefined,
    apply: async () => true,
    merge: (_base, mine) => ({ text: mine, clashes: 0 }),
    away: () => true,
    errorText: String,
  });
  openNotes.add(WORK.id, "n1");
  await session.start();
  session.typed(note.text);
  await p.removedElsewhere(WORK.id);
  await session.leave();
  openNotes.remove(WORK.id, "n1");
  expect((await store.get("n1"))?.text.body).toBe("typed on a train");
  await p.sync();
  expect(p.marked()).toEqual([WORK.id]);
});

it("keeps a note written while the phone deletes the sign-in", async () => {
  const p = await phone();
  const signOut = p.store.signOut;
  jest.spyOn(p.store, "signOut").mockImplementation(async (...args) => {
    await signOut(...args);
    await noteMocks.notes.of(WORK.id).put(note);
  });
  await p.removedElsewhere(WORK.id);
  expect((await noteMocks.notes.of(WORK.id).get("n1"))?.text.body).toBe("typed on a train");
  expect(p.marked()).toEqual([WORK.id]);
});

it("keeps a source whose notes the phone could not read, and lets it go once it can", async () => {
  const p = await phone();
  const disk = memoryDisk(new Map([["n1.json", JSON.stringify(note)]]));
  noteMocks.notes = new Notes(() => disk);
  jest.spyOn(disk, "read").mockRejectedValue(new Error("busy"));
  await p.removedElsewhere(WORK.id);
  expect(disk.files.has("n1.json")).toBe(true);
  expect(p.marked()).toEqual([WORK.id]);
  jest.mocked(disk.read).mockResolvedValue(JSON.stringify({ ...note, unsent: false }));
  await p.sync();
  expect(p.ids()).not.toContain(WORK.id);
});

it("keeps a source whose answers the phone could not read", async () => {
  const p = await phone();
  const saved = JSON.stringify([["q_1", { note: "Monday" }]]);
  noteMocks.flags.set(unsentKey(WORK.id), saved);
  const locked = () => Promise.reject(new Error("locked"));
  const secure = { getItemAsync: locked, setItemAsync: locked, deleteItemAsync: async (k: string) => void noteMocks.flags.delete(k) };
  await unsent.load(secure, WORK.id);
  await p.removedElsewhere(WORK.id);
  expect(noteMocks.flags.get(unsentKey(WORK.id))).toBe(saved);
  expect(p.marked()).toEqual([WORK.id]);
});

it("does not sign in again while the server can't say who that is, and keeps the notes for the next try", async () => {
  const p = await phone();
  await noteMocks.notes.of(WORK.id).put(note);
  await act(() => p.result.current.sources.signOut(WORK.id, true));
  p.server.hold = (path) => (path === "/me" ? Promise.reject(new TypeError("offline")) : undefined);
  await act(() => expect(p.result.current.sources.add(WORK.url, ana)).rejects.toThrow("reach the Cadenza server"));
  expect(p.result.current.sources.conns[WORK.id]?.signedIn).toBe(false);
  p.server.hold = undefined;
  await act(async () => void (await p.result.current.sources.add(WORK.url, ana)));
  expect((await noteMocks.notes.of(WORK.id).get("n1"))?.text.body).toBe("typed on a train");
});

it("lets nobody else sign in until the phone has deleted the last person's notes", async () => {
  const p = await phone();
  const disk = memoryDisk();
  noteMocks.notes = new Notes(() => disk);
  await noteMocks.notes.of(WORK.id).put(note);
  await act(() => p.result.current.sources.signOut(WORK.id, true));
  jest.spyOn(disk, "clear").mockRejectedValueOnce(new Error("busy"));
  p.signsInAs("ben");
  const ben: SourceToken = { kind: "password", token: "ben" };
  await act(() => expect(p.result.current.sources.add(WORK.url, ben)).rejects.toThrow("busy"));
  // What a restart now would find: no sign-in, and Ana's name on her notes.
  expect((await p.store.load()).tokens[WORK.id]).toBeUndefined();
  expect(noteMocks.flags.get(accountKey(WORK.id))).toBe("ana");
  await act(async () => void (await p.result.current.sources.add(WORK.url, ben)));
  expect(noteMocks.flags.get(accountKey(WORK.id))).toBe("ben");
  expect(disk.files.size).toBe(0);
});
