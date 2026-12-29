// A phone can hear many changes from one source in a single poll.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { libItem } from "@cadenza/app-state/test/library";
import type { SourceStore } from "../lib/sourceStore";
import { fakeDisk } from "../test/disk";
import { useSources } from "./useSources";

jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.9.3" }));

afterEach(() => {
  jest.restoreAllMocks();
});

it("refreshes the phone library once for a page of 100 changes", async () => {
  expect(await poll("post.added")).toEqual({ library: 1, machines: 1 });
});

it("delivers device changes without refreshing the phone library", async () => {
  expect(await poll("device.signed_in")).toEqual({ library: 0, machines: 0 });
});

it("takes the new mark off what was read on another device, not off what changed since, without asking the server again", async () => {
  expect(await poll("device.changed", "t_read")).toEqual({ library: 0, machines: 0 });
});

/** Changed after every read the phone hears of. */
const SINCE = "t_since";

async function poll(kind: string, read?: string) {
  const source = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
  const tokens = { [source.id]: { kind: "password", token: "home-token" } };
  const store = {
    load: async () => ({ sources: [source], tokens }),
    getDevice: async () => null,
    signInOf: () => 0,
  } as unknown as SourceStore;
  const disk = fakeDisk({ "sync_v1.json": JSON.stringify({ v: 1, cursor: 1, inbox: [], threads: {}, order: [] }) });
  const diskOf = () => disk;
  const events = Array.from({ length: 100 }, (_, i) => ({
    seq: i + 2,
    kind,
    ref: read && (i % 2 ? read : SINCE),
    thread: kind === "post.added" ? "t" : undefined,
    at: i * 10,
  }));
  let burst = false;
  let library = 0;
  let machines = 0;
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url) => {
    const path = new URL(String(url)).pathname;
    if (path === "/api/v1/events") return Response.json(burst ? { events, last: 101 } : { events: [], last: 1 });
    if (path === "/api/v1/version") return Response.json({ mode: "public" });
    if (path === "/api/v1/threads") return Response.json({ threads: [] });
    if (path === "/api/v1/machines") {
      if (burst) machines++;
      return Response.json({ machines: [] });
    }
    if (path === "/api/v1/library") {
      if (burst) library++;
      const rows = [libItem(read ?? "", { updated_at: 5, unread: true }), libItem(SINCE, { updated_at: 5000, unread: true })];
      return Response.json({ items: read ? rows : [] });
    }
    throw new TypeError("no network");
  });
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(result.current.library.getState().libs[0]?.reachable).toBe(true));
  const sync = result.current.conns[source.id]!.sync;
  await waitFor(() => expect(sync.getState().connection).toBe("polling"));
  const seen: string[] = [];
  result.current.onChange((id, event) => {
    if (source.id === id && event) seen.push(event);
  });
  burst = true;
  await act(async () => sync.reconnect());
  await waitFor(() => expect(sync.getState().cursor).toBe(101));
  if (kind === "post.added") await waitFor(() => expect(library).toBeGreaterThan(0));
  sync.stop();
  const unread = result.current.library
    .getState()
    .libs[0]?.items.filter((i) => i.unread)
    .map((i) => i.id);
  if (read) expect(unread).toEqual([SINCE]);
  // No screen has anything to ask again after a read.
  expect(seen).toEqual(read ? [] : Array(100).fill(kind));
  return { library, machines };
}
