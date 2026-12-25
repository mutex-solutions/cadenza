import { afterEach, describe, expect, it, vi } from "vitest";
import type { SecureStoreLike } from "./session";
import { unsentKey } from "./storeKeys";

const flush = () => new Promise((r) => setTimeout(r, 0));

function phone(data = new Map<string, string>()) {
  const store: SecureStoreLike = {
    getItemAsync: vi.fn(async (k: string) => data.get(k) ?? null),
    setItemAsync: vi.fn(async (k: string, v: string) => void data.set(k, v)),
    deleteItemAsync: vi.fn(async (k: string) => void data.delete(k)),
  };
  return { data, store };
}

/** The app as it starts: nothing in memory. */
async function start(store: SecureStoreLike, ...ids: string[]) {
  vi.resetModules();
  const { unsent } = await import("./unsent");
  await Promise.all(ids.map((id) => unsent.load(store, id)));
  return unsent;
}

afterEach(() => void vi.resetModules());

describe("words not sent", () => {
  it("are back after the app closed, for their own source only", async () => {
    const { store } = phone();
    const before = await start(store, "home", "work");
    before.keep("home", "q1", { choice: "Red", note: "Darker" });
    await flush();
    const after = await start(store, "home", "work");
    expect(after.read("home", "q1")).toEqual({ choice: "Red", note: "Darker" });
    expect(after.read("work", "q1")).toEqual({});
  });

  it("leave the phone once sent, and when the person leaves the source", async () => {
    const { data, store } = phone();
    const unsent = await start(store, "home");
    unsent.keep("home", "q1", { note: "Hm" });
    await flush();
    expect(data.has(unsentKey("home"))).toBe(true);
    unsent.keep("home", "q1", {});
    await flush();
    expect(data.size).toBe(0);
    unsent.keep("home", "q1", { note: "Hm" });
    await flush();
    unsent.forget("home");
    await flush();
    expect(data.size).toBe(0);
  });

  it("are to be sent again when the app closed while they were on their way", async () => {
    const { store } = phone(new Map([[unsentKey("home"), JSON.stringify([["q1", { note: "Hm", sending: "1" }]])]]));
    const unsent = await start(store, "home");
    expect(unsent.read("home", "q1")).toEqual({ note: "Hm", failed: "1" });
  });

  it("typed quickly are written one write at a time, the last ones last", async () => {
    const { data, store } = phone();
    const unsent = await start(store, "home");
    for (const note of ["H", "Hm", "Hmm"]) unsent.keep("home", "q1", { note });
    await flush();
    expect(store.setItemAsync).toHaveBeenCalledTimes(1);
    expect(data.get(unsentKey("home"))).toContain("Hmm");
  });

  it("written while the saved ones load win over them, and a sign-out meanwhile brings none back", async () => {
    const { data, store } = phone(
      new Map([
        [
          unsentKey("home"),
          JSON.stringify([
            ["q1", { note: "old" }],
            ["q2", { note: "kept" }],
          ]),
        ],
      ]),
    );
    const unsent = await start(store);
    let loading = unsent.load(store, "home");
    unsent.keep("home", "q1", { note: "new" });
    await loading;
    expect(unsent.read("home", "q1")).toEqual({ note: "new" });
    await flush();
    expect(data.get(unsentKey("home"))).toContain("kept");
    loading = unsent.load(store, "home");
    unsent.forget("home");
    await loading;
    expect(unsent.read("home", "q1")).toEqual({});
  });

  it("stay in memory when the phone can't write, and a broken saved text gives none", async () => {
    const { store } = phone(new Map([[unsentKey("home"), "{nope"]]));
    vi.mocked(store.setItemAsync).mockRejectedValue(new Error("full"));
    const unsent = await start(store, "home");
    unsent.keep("home", "q1", { note: "Hm" });
    await flush();
    expect(unsent.read("home", "q1")).toEqual({ note: "Hm" });
  });
});

it("forgetting is done only once the phone has none of the words, also of a write on its way", async () => {
  const { data, store } = phone();
  const unsent = await start(store, "home");
  let release = () => {};
  vi.mocked(store.setItemAsync).mockImplementationOnce(async (k, v) => {
    await new Promise<void>((done) => (release = done));
    data.set(k, v);
  });
  unsent.keep("home", "q1", { note: "Ana's" });
  await flush();
  const gone = vi.fn();
  void unsent.forget("home").then(gone);
  await flush();
  expect(gone).not.toHaveBeenCalled();
  release();
  await flush();
  expect(gone).toHaveBeenCalled();
  expect(data.size).toBe(0);
});

describe("saved", () => {
  it("waits for the write under way and the one after it", async () => {
    const { data, store } = phone();
    const unsent = await start(store, "home");
    let release = () => {};
    vi.mocked(store.setItemAsync).mockImplementationOnce(async (k, v) => {
      await new Promise<void>((done) => (release = done));
      data.set(k, v);
    });
    unsent.keep("home", "q1", { note: "first" });
    await flush();
    unsent.keep("home", "q2", { note: "second" });
    const saved = vi.fn();
    void unsent.saved("home").then(saved);
    await flush();
    expect(saved).not.toHaveBeenCalled();
    release();
    await flush();
    expect(saved).toHaveBeenCalled();
    expect(data.get(unsentKey("home"))).toContain("second");
  });

  it("fails when the phone couldn't write, until it can again", async () => {
    const { store } = phone();
    const unsent = await start(store, "home");
    vi.mocked(store.setItemAsync).mockRejectedValueOnce(new Error("full"));
    unsent.keep("home", "q1", { note: "Hm" });
    await expect(unsent.saved("home")).rejects.toThrow();
    unsent.keep("home", "q1", { note: "Hmm" });
    await expect(unsent.saved("home")).resolves.toBeUndefined();
  });
});
