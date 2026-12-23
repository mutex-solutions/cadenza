import { expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import type { SourceStore } from "../lib/sourceStore";
import { fakeDisk } from "../test/disk";
import { useSources } from "./useSources";

jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };

it("says which source was removed, once it is gone from this phone", async () => {
  const fetch = jest.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("no network"));
  const store = {
    load: async () => ({ sources: [HOME], tokens: {} }),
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
  fetch.mockRestore();
});
