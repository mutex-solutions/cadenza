// Removing a source ends its sign-in and forgets it on this phone.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import type { SourceStore } from "../lib/sourceStore";
import { fakeDisk } from "../test/disk";
import { useSources } from "./useSources";

jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };

afterEach(() => {
  jest.restoreAllMocks();
});

it.each(["signed out", "online", "offline"])("removes a source from this phone: %s", async (state) => {
  const logout = `${HOME.url}/api/v1/auth/logout`;
  const fetch = jest.spyOn(globalThis, "fetch").mockImplementation(async (url) => {
    if (url === logout && state === "online") return new Response(null, { status: 204 });
    throw new TypeError("no network");
  });
  const tokens = state === "signed out" ? {} : { [HOME.id]: { kind: "password", token: "home-token" } };
  const store = {
    load: async () => ({ sources: [HOME], tokens }),
    getDevice: async () => null,
    saveSources: jest.fn(async () => undefined),
    signOut: jest.fn(async () => undefined),
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const removed = jest.fn();
  const { result } = await renderHook(() => useSources(store, diskOf, removed));
  await waitFor(() => expect(result.current.list).toHaveLength(1));
  await act(() => result.current.remove(HOME.id));
  expect(store.saveSources).toHaveBeenCalledWith([]);
  expect(result.current.list).toEqual([]);
  expect(removed.mock.calls).toEqual([[HOME.id]]);
  expect(store.signOut).toHaveBeenCalledWith(HOME.id);
  if (state !== "signed out") {
    expect(fetch).toHaveBeenCalledWith(
      logout,
      expect.objectContaining({ method: "POST", headers: expect.objectContaining({ Authorization: "Bearer home-token" }) }),
    );
  }
});
