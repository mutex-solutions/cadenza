import { beforeEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { NoteHold } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { createClient } from "@cadenza/app-transport";
import type { SourceConn } from "../../app/connections";
import { notesFeatureKey } from "../../lib/storeKeys";
import { noteMocks } from "../../test/noteMocks";
import { openNotes } from "./openNotes";
import { useNoteOutbox } from "./useNoteOutbox";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);

const T = (title: string, body: string) => ({ title, body, files: [] });

/** A source with one note written without a connection, as its page left it on the phone. */
async function setup(o: { knownNotes: boolean; limited?: boolean; features?: string[] }) {
  const server = noteServer((call) =>
    o.limited && call.method === "POST"
      ? { status: 429, body: { error: { kind: "rate_limited", message: "wait", retry_after: 60 } } }
      : o.features && call.path === "/api/v1/version"
        ? { body: { version: "0.3.4", features: o.features } }
        : undefined,
  );
  const client = createClient({ fetch: server.fetch });
  const listeners = new Set<() => void>();
  let connection = "offline";
  const conn = {
    signedIn: true,
    source: { id: "home", name: "Home" },
    client,
    sync: { getState: () => ({ connection }), subscribe: (f: () => void) => (listeners.add(f), () => listeners.delete(f)) },
  } as unknown as SourceConn;
  const hold = new NoteHold(client, {}, (n) => new Uint8Array(n).fill(7));
  await noteMocks.notes.of("home").put({ key: "n1", text: T("Trip", "pack"), updatedAt: 1, unsent: true, state: hold.snapshot() });
  if (o.knownNotes) noteMocks.flags.set(notesFeatureKey("home"), "1");
  server.state.down = true;
  return {
    server,
    conns: { home: conn },
    async back() {
      server.state.down = false;
      connection = "live";
      await act(async () => listeners.forEach((f) => f()));
    },
  };
}

beforeEach(() => noteMocks.reset());

it("sends a note written without a connection when its source is back, without the note being opened", async () => {
  const s = await setup({ knownNotes: true });
  await renderHook(() => useNoteOutbox(s.conns));
  expect(s.server.saves()).toHaveLength(0);
  await s.back();
  await waitFor(() => expect(s.server.versions("t_1")).toEqual(["pack"]));
  expect(s.server.saves()[0]).toMatchObject({ title: "Trip", live: true });
  expect(await noteMocks.notes.of("home").get("n1")).toMatchObject({ unsent: false, artifactId: "t_1" });
});

it("leaves an open note to its page", async () => {
  const s = await setup({ knownNotes: true });
  openNotes.add("home", "n1");
  await renderHook(() => useNoteOutbox(s.conns));
  await s.back();
  await act(async () => undefined);
  expect(s.server.saves()).toHaveLength(0);
  openNotes.remove("home", "n1");
});

it("sends nothing to a source never heard to save canvases by itself", async () => {
  const s = await setup({ knownNotes: false });
  await renderHook(() => useNoteOutbox(s.conns));
  await s.back();
  await act(async () => undefined);
  expect(s.server.calls).toHaveLength(0);
});

it("sends nothing to a source that took notes once and is an older server by now", async () => {
  const s = await setup({ knownNotes: true, features: ["editing"] });
  await renderHook(() => useNoteOutbox(s.conns));
  await s.back();
  await waitFor(() => expect(noteMocks.flags.has(notesFeatureKey("home"))).toBe(false));
  expect(s.server.saves()).toHaveLength(0);
  expect((await noteMocks.notes.of("home").get("n1"))?.unsent).toBe(true);
});

it("asks nothing more for a note once its person signed out in the middle of the save", async () => {
  const s = await setup({ knownNotes: true });
  let asked = -1;
  // The save is refused, and by then somebody else may be signed in: the hold would read the note and save again.
  s.server.state.before = () => {
    const { newId } = new NoteHold(s.conns.home.client, {}, (n) => new Uint8Array(n).fill(7)).snapshot();
    s.server.oldDraft(newId, undefined, "another text");
    void noteMocks.notes.forget("home");
    asked = s.server.calls.length;
  };
  await renderHook(() => useNoteOutbox(s.conns));
  await s.back();
  await waitFor(() => expect(asked).toBeGreaterThan(0));
  await act(async () => undefined);
  expect(s.server.calls).toHaveLength(asked);
  expect(await noteMocks.notes.of("home").list()).toEqual([]);
});

it("wakes at the source deadline without another event", async () => {
  const options = { knownNotes: true, limited: true };
  const s = await setup(options);
  jest.useFakeTimers();
  try {
    await renderHook(() => useNoteOutbox(s.conns));
    await s.back();
    await act(async () => jest.advanceTimersByTimeAsync(59_999));
    expect(s.server.saves()).toHaveLength(1);
    options.limited = false;
    await act(async () => jest.advanceTimersByTimeAsync(1));
    expect(s.server.saves()).toHaveLength(2);
  } finally {
    jest.useRealTimers();
  }
});

it("keeps a source's wait when the list of connections changes", async () => {
  const options = { knownNotes: true, limited: true };
  const s = await setup(options);
  jest.useFakeTimers();
  try {
    const { rerender } = await renderHook(() => useNoteOutbox({ ...s.conns }));
    await s.back();
    options.limited = false;
    await rerender(undefined);
    await act(async () => jest.advanceTimersByTimeAsync(59_999));
    expect(s.server.saves()).toHaveLength(1);
    await act(async () => jest.advanceTimersByTimeAsync(1));
    expect(s.server.saves()).toHaveLength(2);
  } finally {
    jest.useRealTimers();
  }
});
