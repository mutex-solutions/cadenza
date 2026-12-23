import { expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import * as Notifications from "expo-notifications";
import { artifactOpened, DraftHold, serializeRecent } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import type { SecureStoreLike } from "../lib/session";
import { createSourceStore, type SourceToken } from "../lib/sourceStore";
import { STORE_KEYS } from "../lib/storeKeys";
import { unsent } from "../lib/unsent";
import { fakeDisk } from "../test/disk";
import { unsavedCanvases } from "../features/canvas/unsavedCanvases";
import { phoneRecent } from "./recent";
import { useForgetPeople } from "./useForgetPeople";
import { useSources } from "./useSources";

jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("expo-notifications", () => ({
  dismissAllNotificationsAsync: jest.fn(async () => undefined),
  setBadgeCountAsync: jest.fn(async () => true),
}));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
const WORK = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };
const tokenOf = (account: string): SourceToken => ({ kind: "password", token: account });
const opened = [HOME, WORK].map((s) => ({
  ...artifactOpened({ source: s.id, origin: s.url, where: s.name, id: "t1", title: `Ana's ${s.name} plan` }),
  openedAt: 1,
}));

/** A phone signed in to both sources as ana, on servers where a token is the account's name ("gone" is refused). */
async function phone() {
  jest.mocked(Notifications.dismissAllNotificationsAsync).mockClear();
  jest.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const account = new Headers(init?.headers).get("Authorization")?.replace("Bearer ", "") ?? "";
    if (String(input).endsWith("/api/v1/me")) return new Response(JSON.stringify({ owner_id: account }), { status: 200 });
    throw new TypeError("no network");
  });
  const data = new Map([[STORE_KEYS.recent as string, serializeRecent(opened)]]);
  const secure: SecureStoreLike = {
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => void data.set(k, v),
    deleteItemAsync: async (k) => void data.delete(k),
  };
  const store = createSourceStore(secure);
  await store.saveSources([HOME, WORK]);
  for (const s of [HOME, WORK]) {
    await store.setToken(s.id, tokenOf("ana"));
    await store.signedInAs(s.id, "ana", false);
  }
  const disk = fakeDisk();
  const diskOf = () => disk;
  const recent = phoneRecent(secure);
  const { result } = await renderHook(() => {
    const sources = useSources(store, diskOf);
    useForgetPeople(store, sources.conns, recent);
    return sources;
  });
  await waitFor(() => expect(result.current.list).toHaveLength(2));
  const titles = () => recent.getState().entries.map((e) => e.title);
  return { result, titles, data };
}

it("signing out of a source drops what was opened there, and signing out of the last one drops it all", async () => {
  const { result, titles, data } = await phone();
  await act(() => result.current.signOut(HOME.id));
  expect(titles()).toEqual(["Ana's Work plan"]);
  expect(Notifications.dismissAllNotificationsAsync).toHaveBeenCalledTimes(1);
  await act(() => result.current.remove(WORK.id));
  expect(titles()).toEqual([]);
  await waitFor(() => expect(data.get(STORE_KEYS.recent)).toBe("[]"));
});

it("signing out drops what was written there and not sent, and keeps the other source's", async () => {
  const { result } = await phone();
  for (const s of [HOME, WORK]) unsent.keep(s.id, "q1", { text: "Too long" });
  await act(() => result.current.signOut(HOME.id));
  expect(unsent.read(HOME.id, "q1")).toEqual({});
  expect(unsent.read(WORK.id, "q1")).toEqual({ text: "Too long" });
  unsent.forget(WORK.id);
});

it("someone else signing in over a source gets none of the last person's rows or search", async () => {
  const { result, titles } = await phone();
  await act(async () => void result.current.library.setFilter({ ...result.current.library.getState().filter, q: "salary" }));
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ben"))));
  expect(titles()).toEqual(["Ana's Work plan"]);
  expect(result.current.library.getState().filter.q).toBe("");
});

it("canvas text that was not saved goes with its person, and stays for the other source's", async () => {
  const { result } = await phone();
  const unsaved = { content: { title: "", body: "Ana's words", files: [] }, error: null, hold: new DraftHold(createClient()) };
  const [home, work] = [unsavedCanvases.owner(HOME.id), unsavedCanvases.owner(WORK.id)];
  for (const owner of [home, work]) unsavedCanvases.keep(owner, "new", unsaved);
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ben"))));
  expect(unsavedCanvases.take(unsavedCanvases.owner(HOME.id), "new")).toBeUndefined();
  expect(unsavedCanvases.isHere(home)).toBe(false);
  expect(unsavedCanvases.take(work, "new")).toBe(unsaved);
});

it("the same person signing in again keeps their rows and search", async () => {
  const { result, titles } = await phone();
  await act(async () => void result.current.library.setFilter({ ...result.current.library.getState().filter, q: "salary" }));
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ana"))));
  expect(titles()).toHaveLength(2);
  expect(result.current.library.getState().filter.q).toBe("salary");
});
