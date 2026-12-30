// A replacement server can give its first account the same name as the original one.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { somethingWaits } from "../features/sources/waitingHere";
import { createSourceStore } from "../lib/sourceStore";
import { signInKey, unsentKey } from "../lib/storeKeys";
import { unsent } from "../lib/unsent";
import { fakeDisk } from "../test/disk";
import { noteMocks, secureStoreModule } from "../test/noteMocks";
import { useSources } from "./useSources";

type Mocks = typeof import("../test/noteMocks");
jest.mock("../features/note/notes", () => jest.requireActual<Mocks>("../test/noteMocks").notesModule);
jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));

const home = { id: "home.example", name: "Studio", url: "https://home.example", addedAt: 0 };
const away = "https://away.example";
const { id, url } = home;
const secure = secureStoreModule.secureStore;
const message =
  "Another server is at this address now. Your unsent notes for the old one are still here. Remove Studio to delete them, then sign in again.";
const drawing = { name: "map.excalidraw", type: "application/octet-stream", size: 3, sha256: "a".repeat(64) };
const note = { key: "map", text: { title: "", body: "", files: [drawing] }, unsent: true, updatedAt: 1 };

afterEach(async () => {
  jest.restoreAllMocks();
  await unsent.forget(id);
  noteMocks.reset();
});

async function phone(upgrade = false) {
  let server: string | undefined = "original";
  jest.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const path = new URL(String(input)).pathname;
    if (path.endsWith("/me")) return Response.json({ owner_id: "o_owner", server_id: server });
    if (path.endsWith("/version")) return Response.json({ mode: "public", server_id: server });
    throw new TypeError("offline");
  });
  const disk = fakeDisk();
  const other = fakeDisk();
  const diskOf = (key: string) => (key === id ? disk : other);
  const start = async () => {
    const store = createSourceStore(secure);
    const view = await renderHook(() => useSources(store, diskOf, { waits: somethingWaits }));
    await waitFor(() => expect(view.result.current.list).toHaveLength(1));
    return view;
  };
  const before = createSourceStore(secure);
  await before.saveSources([home]);
  await before.signedInAs(id, "o_owner", false);
  const token = { kind: "password" as const, token: "fixture" };
  if (upgrade) await before.setToken(id, token);
  let view = await start();
  const add = (at = url, asked?: string) => view.result.current.add(at, token, asked);
  if (upgrade) await waitFor(() => expect(view.result.current.modes[id]).toBe("Public"));
  else await act(async () => void (await add()));
  await act(() => view.result.current.signOut(id, true));
  await view.unmount();
  server = "replacement";
  view = await start();
  disk.files.set("a_1.json", "{}");
  return { add, disk, at: (next?: string) => (server = next), sources: () => view.result.current.list };
}

it("stops while words wait", async () => {
  const p = await phone();
  noteMocks.flags.set(unsentKey(id), JSON.stringify([["q_1", { choice: "Red", queued: "1" }]]));
  await unsent.load(secure, id);
  const saved = new Map(noteMocks.flags);
  const write = jest.spyOn(secure, "setItemAsync").mockRejectedValue(new Error("full"));
  const remove = jest.spyOn(secure, "deleteItemAsync");
  await act(() => expect(p.add()).rejects.toThrow(message));
  expect(write).not.toHaveBeenCalled();
  expect(remove).not.toHaveBeenCalled();
  expect(noteMocks.flags).toEqual(saved);
  expect(unsent.read(id, "q_1").choice).toBe("Red");
  expect(p.disk.files.has("a_1.json")).toBe(true);
});

it("goes on when nothing waits", async () => {
  const p = await phone();
  const before = noteMocks.flags.get(signInKey(id));
  await act(async () => void (await p.add()));
  expect(noteMocks.flags.get(signInKey(id))).not.toBe(before);
  expect(p.disk.files.has("a_1.json")).toBe(false);
});

it("the old server back has its words", async () => {
  const p = await phone(true);
  await noteMocks.notes.of(id).put(note);
  const before = noteMocks.flags.get(signInKey(id));
  await act(() => expect(p.add()).rejects.toThrow(message));
  p.at("original");
  await act(async () => void (await p.add()));
  expect(noteMocks.flags.get(signInKey(id))).toBe(before);
  expect(await noteMocks.notes.of(id).get(note.key)).toEqual(note);
});

it("a moved server with another id is another", async () => {
  const p = await phone();
  await noteMocks.notes.of(id).put(note);
  await act(() => expect(p.add(away, url)).rejects.toThrow(message));
  expect(p.sources()?.[0]?.url).toBe(url);
  p.at("original");
  await act(async () => void (await p.add(away, url)));
  expect(p.sources()?.[0]?.url).toBe(away);
  p.at("replacement");
  await act(() => expect(p.add(away)).rejects.toThrow(message));
});

it("leaves the old source in place when a different server answers a move and nothing waits", async () => {
  const p = await phone();
  await act(async () => void (await p.add(away, url)));
  expect(p.sources()?.map((s) => s.url)).toEqual([url, away]);
  expect(p.disk.files.has("a_1.json")).toBe(true);
});

it("a server without an id changes nothing", async () => {
  const p = await phone();
  p.at();
  await noteMocks.notes.of(id).put(note);
  const before = noteMocks.flags.get(signInKey(id));
  await act(async () => void (await p.add()));
  expect(noteMocks.flags.get(signInKey(id))).toBe(before);
});
