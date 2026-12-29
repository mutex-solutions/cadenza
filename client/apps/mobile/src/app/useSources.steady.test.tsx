// A change to one source leaves the connections of the others as they are: an artifact open on another source keeps
// its change feed, its loaded text and the page it draws.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import type { OwedSignOut, SourceStore } from "../lib/sourceStore";
import { fakeDisk } from "../test/disk";
import { useSources } from "./useSources";

jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.9.3" }));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
const WORK = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };

afterEach(() => {
  jest.restoreAllMocks();
});

async function twoSources() {
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url) => {
    if (url === `${WORK.url}/api/v1/me`) return Response.json({ owner_id: "new" });
    throw new TypeError("no network");
  });
  let owed: OwedSignOut[] = [];
  const store = {
    load: async () => ({
      sources: [HOME, WORK],
      tokens: { [HOME.id]: { kind: "password", token: "home-token" }, [WORK.id]: { kind: "password", token: "work-token" } },
    }),
    getDevice: async () => null,
    signInOf: () => 0,
    signedInAs: async () => true,
    setToken: async () => undefined,
    forgetLeftovers: async () => undefined,
    saveSources: jest.fn(async () => undefined),
    signOut: jest.fn(async () => undefined),
    changeOwedSignOuts: async (change: (list: OwedSignOut[]) => OwedSignOut[]) => void (owed = change(owed)),
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(result.current.list).toHaveLength(2));
  return result;
}

it("sends nothing of the last person's connection as the one who signs in next", async () => {
  const result = await twoSources();
  const before = result.current.conns[WORK.id]!;
  jest.mocked(globalThis.fetch).mockImplementation(async () => Response.json({ owner_id: "new" }));
  const sent = () => jest.mocked(globalThis.fetch).mock.calls.filter(([url]) => String(url).includes("/star")).length;
  await act(async () => void (await result.current.add(WORK.url, { kind: "password", token: "new" })));
  await expect(before.client.call("star", { params: { id: "a1" } })).rejects.toThrow();
  expect(sent()).toBe(0);
  await result.current.conns[WORK.id]!.client.call("star", { params: { id: "a1" } });
  expect(sent()).toBe(1);
  expect(result.current.isSignedIn(WORK.id, { kind: "password", token: "new" })).toBe(true);
  expect(result.current.isSignedIn(WORK.id, { kind: "password", token: "work-token" })).toBe(false);
});

it("keeps a source's connection when another source is renamed", async () => {
  const result = await twoSources();
  const before = result.current.conns[HOME.id];
  await act(() => result.current.rename(WORK.id, "Office"));
  expect(result.current.list?.find((s) => s.id === WORK.id)?.name).toBe("Office");
  // Compared here: the matcher can't print two change feeds.
  expect(result.current.conns[HOME.id]?.sync === before?.sync).toBe(true);
});

it("does not stop an open feed when adding or removing another source", async () => {
  const result = await twoSources();
  const home = result.current.conns[HOME.id]!;
  const stop = jest.spyOn(home.sync, "stop");
  await act(() => result.current.addSignedOut("https://third.example"));
  await act(() => result.current.remove(WORK.id));
  expect(result.current.conns[WORK.id]).toBeUndefined();
  expect(stop).not.toHaveBeenCalled();
  expect(result.current.conns[HOME.id] === home).toBe(true);
});

it("replaces only the connection that gets a new sign-in", async () => {
  const result = await twoSources();
  const before = result.current.conns;
  await act(async () => void (await result.current.add(WORK.url, { kind: "password", token: "new", deviceId: "next" })));
  expect(result.current.conns[WORK.id]?.trustedDeviceId).toBe("next");
  expect(result.current.conns[WORK.id]?.sync === before[WORK.id]?.sync).toBe(false);
  expect(result.current.conns[HOME.id] === before[HOME.id]).toBe(true);
});

it("keeps a source's connection when another source is signed out", async () => {
  const result = await twoSources();
  const before = result.current.conns[HOME.id];
  await act(() => result.current.signOut(WORK.id));
  expect(result.current.isSignedIn(WORK.id)).toBe(false);
  // Compared here: the matcher can't print two change feeds.
  expect(result.current.conns[HOME.id]?.sync === before?.sync).toBe(true);
});
