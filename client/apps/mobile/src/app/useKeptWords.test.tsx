import { afterEach, expect, it, jest } from "@jest/globals";
import { renderHook, waitFor } from "@testing-library/react-native";
import type { SecureStoreLike } from "../lib/session";
import { unsavedCanvasKey, unsentKey } from "../lib/storeKeys";
import { unsent } from "../lib/unsent";
import { heldFiles } from "../native/heldFiles";
import { useKeptWords } from "./useKeptWords";

jest.mock("../native/heldFiles", () => ({ heldFiles: { sweep: jest.fn() } }));

const HOME = { id: "home", name: "Home", url: "https://home.example", addedAt: 0 };
const WORK = { id: "work", name: "Work", url: "https://work.example", addedAt: 1 };

afterEach(() => [HOME, WORK].forEach((s) => unsent.forget(s.id)));

it("is ready once the words written before the app closed are back, and loads a source added later", async () => {
  const get = jest.fn(async (k: string) => (k === unsentKey("home") ? JSON.stringify([["q1", { note: "Hm" }]]) : null));
  const store = { getItemAsync: get, setItemAsync: async () => undefined, deleteItemAsync: async () => undefined } as SecureStoreLike;
  const { result, rerender } = await renderHook((p: { list?: (typeof HOME)[] }) => useKeptWords(store, p.list), { initialProps: {} });
  expect(result.current).toBe(false);
  await rerender({ list: [HOME] });
  await waitFor(() => expect(result.current).toBe(true));
  expect(unsent.read("home", "q1")).toEqual({ note: "Hm" });
  await rerender({ list: [HOME, WORK] });
  await waitFor(() => expect(get).toHaveBeenCalledWith(unsentKey("work")));
  const keys = [HOME, WORK].flatMap((s) => [unsentKey(s.id), unsavedCanvasKey(s.id)]);
  expect(get.mock.calls.map(([k]) => k)).toEqual(keys);
});

it("waits for the words an earlier list began to load", async () => {
  let give: (text: string) => void = () => undefined;
  const held = new Promise<string>((r) => (give = r));
  const store = {
    getItemAsync: (k: string) => (k === unsentKey("work") ? held : Promise.resolve(null)),
    setItemAsync: async () => undefined,
    deleteItemAsync: async () => undefined,
  } as SecureStoreLike;
  const { result, rerender } = await renderHook((p: { list: (typeof HOME)[] }) => useKeptWords(store, p.list), {
    initialProps: { list: [HOME, WORK] },
  });
  await rerender({ list: [HOME, WORK] });
  expect(result.current).toBe(false);
  give(JSON.stringify([["q1", { note: "Monday" }]]));
  await waitFor(() => expect(result.current).toBe(true));
  expect(unsent.read("work", "q1")).toEqual({ note: "Monday" });
});

it("clears files attached to words that are gone, and keeps those of words that are there or can't be read", async () => {
  const sweep = jest.mocked(heldFiles.sweep);
  sweep.mockClear();
  const words = JSON.stringify([["q1", { files: '[{"id":"f1","name":"a.png","size":1,"type":"image/png"}]' }]]);
  const get = async (k: string) => {
    if (k === unsentKey("work")) throw new Error("locked");
    return k === unsentKey("home") ? words : null;
  };
  const store = { getItemAsync: get, setItemAsync: async () => undefined, deleteItemAsync: async () => undefined } as SecureStoreLike;
  const { result } = await renderHook(() => useKeptWords(store, [HOME, WORK]));
  await waitFor(() => expect(result.current).toBe(true));
  expect(sweep.mock.calls.map(([id]) => id)).toEqual(["home"]);
  const named = sweep.mock.calls[0]![1];
  expect([named("f1"), named("f2")]).toEqual([true, false]);
});
