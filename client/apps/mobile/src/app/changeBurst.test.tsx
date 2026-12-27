// A phone can hear many changes from one source in a single poll.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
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

async function poll(kind: string) {
  const source = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
  const tokens = { [source.id]: { kind: "password", token: "home-token" } };
  const store = {
    load: async () => ({ sources: [source], tokens }),
    getDevice: async () => null,
    signInOf: () => 0,
  } as unknown as SourceStore;
  const disk = fakeDisk({ "sync_v1.json": JSON.stringify({ v: 1, cursor: 1, inbox: [], threads: {}, order: [] }) });
  const diskOf = () => disk;
  const events = Array.from({ length: 100 }, (_, i) => ({ seq: i + 2, kind, thread: kind === "post.added" ? "t" : undefined, at: i * 10 }));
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
      return Response.json({ items: [] });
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
  expect(seen).toEqual(Array(100).fill(kind));
  return { library, machines };
}
