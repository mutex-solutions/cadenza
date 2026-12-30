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
import { noteMocks } from "../test/noteMocks";
import { heldFiles } from "../native/heldFiles";
import { notePrefs } from "../native/notePrefs";
import { forgetUnsavedCanvases, unsavedCanvases } from "../features/canvas/unsavedCanvases";
import { phoneRecent } from "./recent";
import { useForgetPeople } from "./useForgetPeople";
import { useSources } from "./useSources";

jest.mock("../features/note/notes", () => jest.requireActual<typeof import("../test/noteMocks")>("../test/noteMocks").notesModule);
jest.mock("../native/secureStore", () => jest.requireActual<typeof import("../test/noteMocks")>("../test/noteMocks").secureStoreModule);
jest.mock("../native/heldFiles", () => ({ heldFiles: { forget: jest.fn(), sweep: jest.fn() } }));
jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("expo-notifications", () => ({
  dismissAllNotificationsAsync: jest.fn(async () => undefined),
  dismissNotificationAsync: jest.fn(async () => undefined),
  getPresentedNotificationsAsync: jest.fn(async () => []),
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
  jest.mocked(Notifications.dismissNotificationAsync).mockClear();
  /** When on, the home server says the sign-in has ended. */
  const state = { ended: false };
  jest.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    if (state.ended && String(input).startsWith(HOME.url))
      return Response.json({ error: { code: "unauthorized", message: "sign in" } }, { status: 401 });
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
    await store.setDevice(s.id, { deviceId: s.id, route: "relay", relayServer: `relay-${s.name}` });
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
  return { result, titles, data, state, store };
}

it("signing out of a source drops what was opened there, and signing out of the last one drops it all", async () => {
  const { result, titles, data } = await phone();
  await act(() => result.current.signOut(HOME.id));
  expect(titles()).toEqual(["Ana's Work plan"]);
  expect(Notifications.dismissAllNotificationsAsync).not.toHaveBeenCalled();
  await act(() => result.current.remove(WORK.id));
  expect(Notifications.dismissAllNotificationsAsync).toHaveBeenCalledTimes(1);
  expect(titles()).toEqual([]);
  await waitFor(() => expect(data.get(STORE_KEYS.recent)).toBe("[]"));
});

/** The phone shows a notification of each of these servers, or one that names none. */
const shows = (...servers: (string | undefined)[]) =>
  jest.mocked(Notifications.getPresentedNotificationsAsync).mockResolvedValue(
    servers.map((server) => ({
      request: { identifier: server ?? "unnamed", content: { data: { kind: "question", ...(server ? { server } : {}) } } },
    })) as unknown as Notifications.Notification[],
  );

it("signing out of a source takes its notifications off the screen and leaves the other source's", async () => {
  const { result } = await phone();
  shows("relay-Home", "relay-Work", undefined);
  await act(() => result.current.signOut(HOME.id));
  await waitFor(() => expect(jest.mocked(Notifications.dismissNotificationAsync).mock.calls).toEqual([["relay-Home"], ["unnamed"]]));
  expect(Notifications.dismissAllNotificationsAsync).not.toHaveBeenCalled();
});

it.each([HOME, WORK])("signing out of $name keeps only the other server's current and earlier notifications", async (leaving) => {
  const { result, store } = await phone();
  for (const s of [HOME, WORK]) {
    for (const suffix of ["second", "third"]) {
      await store.setDevice(s.id, { deviceId: suffix, route: "relay", relayServer: `relay-${s.name}-${suffix}` });
    }
  }
  const names = (s: typeof HOME) => ["", "-second", "-third"].map((suffix) => `relay-${s.name}${suffix}`);
  shows(...names(HOME), ...names(WORK), "unknown", undefined);
  await act(() => result.current.signOut(leaving.id));
  expect(jest.mocked(Notifications.dismissNotificationAsync).mock.calls.map(([id]) => id)).toEqual([
    ...names(leaving),
    "unknown",
    "unnamed",
  ]);
  expect(Notifications.dismissAllNotificationsAsync).not.toHaveBeenCalled();
});

it("a server that switched to direct delivery and back keeps its earlier notifications", async () => {
  const { result, store } = await phone();
  await store.setDevice(WORK.id, { deviceId: "mid", route: "fcm" });
  await store.setDevice(WORK.id, { deviceId: "new", route: "relay", relayServer: "new-work" });
  shows("relay-Work", "new-work", "unknown");
  await act(() => result.current.signOut(HOME.id));
  expect(jest.mocked(Notifications.dismissNotificationAsync).mock.calls).toEqual([["unknown"]]);
});

it("a new account does not keep the previous account's relay names", async () => {
  const { result, store } = await phone();
  await act(async () => void (await result.current.add(WORK.url, tokenOf("ben"))));
  await store.setDevice(WORK.id, { deviceId: "new", route: "relay", relayServer: "new-work" });
  jest.mocked(Notifications.dismissNotificationAsync).mockClear();
  shows("relay-Work", "new-work");
  await act(() => result.current.signOut(HOME.id));
  expect(jest.mocked(Notifications.dismissNotificationAsync).mock.calls).toEqual([["relay-Work"]]);
});

it("signing out of one of two addresses of the same server takes that server's notifications", async () => {
  const { result, store } = await phone();
  await store.setDevice(WORK.id, { deviceId: "w", route: "relay", relayServer: "relay-Home" });
  shows("relay-Home");
  await act(() => result.current.signOut(HOME.id));
  await waitFor(() => expect(jest.mocked(Notifications.dismissNotificationAsync).mock.calls).toEqual([["relay-Home"]]));
});

it.each<[string, { home?: string; work?: string; same?: boolean }, string[]]>([
  ["the source that stays: it keeps its notification", { home: "relay-Home" }, ["relay-Home"]],
  ["the source that is left: only its own go", { work: "relay-Work" }, ["relay-Home"]],
  ["the source that is left, another address of the server that stays", { work: "relay-Work", same: true }, ["relay-Home", "relay-Work"]],
  ["both: what may be of the one that is left goes", {}, ["relay-Home", "relay-Work"]],
])("a registration from before servers had names, of %s", async (_, { home, work, same }, gone) => {
  const { result, store } = await phone();
  await store.signedInAs(WORK.id, same ? "ana" : "ana-at-work", false);
  for (const [id, relayServer] of [
    [HOME.id, home],
    [WORK.id, work],
  ] as const) {
    // An older install never knew the names saved by phone().
    await store.forgetDevice(id);
    await store.setDevice(id, { deviceId: id, ...(relayServer ? { relayServer } : {}) });
  }
  jest.mocked(Notifications.dismissNotificationAsync).mockClear();
  shows("relay-Home", "relay-Work");
  await act(() => result.current.signOut(HOME.id));
  await waitFor(() => expect(jest.mocked(Notifications.dismissNotificationAsync).mock.calls.map(([n]) => n)).toEqual(gone));
});

it("signing out drops what was written there and not sent, and keeps the other source's", async () => {
  const { result } = await phone();
  for (const s of [HOME, WORK]) unsent.keep(s.id, "q1", { text: "Too long" });
  await act(() => result.current.signOut(HOME.id));
  expect(unsent.read(HOME.id, "q1")).toEqual({});
  expect(unsent.read(WORK.id, "q1")).toEqual({ text: "Too long" });
  unsent.forget(WORK.id);
});

it("signing out is done only once the phone has none of the words", async () => {
  const { result } = await phone();
  let release = () => {};
  const forget = jest.spyOn(unsent, "forget").mockReturnValueOnce(new Promise<void>((done) => (release = done)));
  const done = jest.fn();
  await act(async () => void result.current.signOut(HOME.id).then(done));
  await waitFor(() => expect(forget).toHaveBeenCalledWith(HOME.id));
  await act(async () => new Promise((r) => setTimeout(r, 0)));
  expect(done).not.toHaveBeenCalled();
  await act(async () => release());
  await waitFor(() => expect(done).toHaveBeenCalled());
  forget.mockRestore();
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
  const client = createClient();
  const unsaved = { content: { title: "", body: "Ana's words", files: [] }, error: null, hold: new DraftHold(client) };
  const [home, work] = [unsavedCanvases.owner(HOME.id), unsavedCanvases.owner(WORK.id)];
  for (const owner of [home, work]) unsavedCanvases.keep(owner, "new", unsaved);
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ben"))));
  expect(unsavedCanvases.take(unsavedCanvases.owner(HOME.id), "new", client)).toBeUndefined();
  expect(unsavedCanvases.isHere(home)).toBe(false);
  expect(unsavedCanvases.take(work, "new", client)?.content.body).toBe("Ana's words");
  forgetUnsavedCanvases(WORK.id);
});

it("a sign-in that ended keeps the person's words for them, and gives them to nobody else", async () => {
  const { result, state, titles } = await phone();
  unsent.keep(HOME.id, "q1", { text: "Too long" });
  const signsBackInAs = async (account: string) => {
    state.ended = true;
    await act(async () => void (await result.current.conns[HOME.id]?.client.call("inbox").catch(() => undefined)));
    expect(result.current.conns[HOME.id]?.signedIn).toBe(false);
    state.ended = false;
    await act(async () => void (await result.current.add(HOME.url, tokenOf(account))));
  };
  await signsBackInAs("ana");
  expect(unsent.read(HOME.id, "q1")).toEqual({ text: "Too long" });
  expect(titles()).toEqual(["Ana's Work plan"]);
  await signsBackInAs("ben");
  expect(unsent.read(HOME.id, "q1")).toEqual({});
});

it("signing out drops the words also when the server had ended the sign-in already", async () => {
  const { result, state } = await phone();
  unsent.keep(HOME.id, "q1", { text: "Too long" });
  state.ended = true;
  await act(() => result.current.signOut(HOME.id));
  expect(unsent.read(HOME.id, "q1")).toEqual({});
});

it("signing out to sign in again keeps the words for the same person only", async () => {
  const { result } = await phone();
  unsent.keep(HOME.id, "q1", { text: "Too long" });
  await act(() => result.current.signOut(HOME.id, true));
  expect(result.current.conns[HOME.id]?.signedIn).toBe(false);
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ana"))));
  expect(unsent.read(HOME.id, "q1")).toEqual({ text: "Too long" });
  await act(() => result.current.signOut(HOME.id, true));
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ben"))));
  expect(unsent.read(HOME.id, "q1")).toEqual({});
});

it("the files attached to unsent words stay for the same person signing in again, and go with a sign-out or for someone else", async () => {
  const { result } = await phone();
  const forgotten = jest.mocked(heldFiles.forget);
  forgotten.mockReset();
  await act(() => result.current.signOut(HOME.id, true));
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ana"))));
  expect(forgotten).not.toHaveBeenCalled();
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ben"))));
  expect(forgotten.mock.calls).toEqual([[HOME.id]]);
  await act(() => result.current.signOut(WORK.id));
  expect(forgotten.mock.calls).toEqual([[HOME.id], [WORK.id]]);
});

it("the same person signing in again keeps their rows and search", async () => {
  const { result, titles } = await phone();
  await act(async () => void result.current.library.setFilter({ ...result.current.library.getState().filter, q: "salary" }));
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ana"))));
  expect(titles()).toHaveLength(2);
  expect(result.current.library.getState().filter.q).toBe("salary");
});

it.each(["signing out", "removing the source", "someone else signing in"])(
  "%s deletes the notes written for it, and no other's",
  async (how) => {
    noteMocks.reset();
    const { result } = await phone();
    const note = { key: "n1", text: { title: "", body: "Ana's", files: [] }, updatedAt: 1, unsent: true };
    for (const s of [HOME, WORK]) await noteMocks.notes.of(s.id).put(note);
    await act(async () => {
      if (how === "signing out") await result.current.signOut(HOME.id);
      else if (how === "removing the source") await result.current.remove(HOME.id);
      else await result.current.add(HOME.url, tokenOf("ben"));
    });
    expect(await noteMocks.notes.of(HOME.id).list()).toEqual([]);
    expect(await noteMocks.notes.of(WORK.id).list()).toHaveLength(1);
  },
);

it("someone else on the phone starts notes as Only you, whatever the last person chose", async () => {
  const { result } = await phone();
  await notePrefs.setStart("level");
  expect(await notePrefs.start()).toBe("level");
  await act(() => result.current.signOut(HOME.id));
  await act(() => result.current.remove(WORK.id));
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ben"))));
  await waitFor(() => expect(result.current.conns[HOME.id]?.signedIn).toBe(true));
  expect(await notePrefs.start()).toBe("owner");
});

it("someone else signing in over a source starts notes as Only you and hasn't seen the notice, also while another source stays", async () => {
  const { result } = await phone();
  await notePrefs.setStart("level");
  await notePrefs.setFlag("notesNoticeSeen", true);
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ben"))));
  expect(await notePrefs.start()).toBe("owner");
  expect(await notePrefs.flag("notesNoticeSeen")).toBe(false);
});

it("signing out of one of two sources, or signing in again, keeps how the person's notes start", async () => {
  const { result } = await phone();
  await notePrefs.setStart("level");
  await act(() => result.current.signOut(HOME.id));
  await act(async () => void (await result.current.add(HOME.url, tokenOf("ana"))));
  expect(await notePrefs.start()).toBe("level");
});
