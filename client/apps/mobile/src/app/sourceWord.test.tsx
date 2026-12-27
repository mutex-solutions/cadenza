// A source that was out of reach when the app started gets its word once its server answers.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import type { SourceStore } from "../lib/sourceStore";
import { fakeDisk } from "../test/disk";
import { useSources } from "./useSources";

jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.9.3" }));
const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
afterEach(() => {
  jest.restoreAllMocks();
});

it("asks again what a source is when it was out of reach at the start", async () => {
  let on = false;
  let asked = 0;
  jest.spyOn(globalThis, "fetch").mockImplementation(async (u) => {
    const path = new URL(String(u)).pathname;
    if (path === "/api/v1/version") asked++;
    if (!on) throw new TypeError("no network");
    if (path === "/api/v1/version") return Response.json({ mode: "public", min_app_version: "0.1.0" });
    if (path === "/api/v1/library") return Response.json({ items: [] });
    if (path === "/api/v1/machines") return Response.json({ machines: [] });
    throw new TypeError("no network");
  });
  const store = {
    load: async () => ({ sources: [HOME], tokens: { [HOME.id]: { kind: "password", token: "t" } } }),
    getDevice: async () => null,
    signInOf: () => 0,
  } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(asked).toBe(1));
  const lib = () => result.current.library.getState().libs[0];
  await waitFor(() => expect(lib()?.reachable).toBe(false));
  on = true;
  await act(async () => void (await result.current.library.refresh()));
  await waitFor(() => expect(lib()?.reachable).toBe(true));
  result.current.conns[HOME.id]?.sync.stop();
  expect(result.current.modes).toEqual({ [HOME.id]: "Public" });
});
