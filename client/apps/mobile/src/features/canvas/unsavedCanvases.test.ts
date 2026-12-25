// Canvas text on the phone when the app closes and starts again.
import { createClient } from "@cadenza/app-transport";
import { afterEach, expect, it, vi } from "vitest";
import type { SecureStoreLike } from "../../lib/session";
import { unsavedCanvasKey } from "../../lib/storeKeys";

vi.mock("../../native/randomBytes", () => ({ randomBytes: (n: number) => new Uint8Array(n) }));

const flush = () => new Promise((r) => setTimeout(r, 0));
const client = createClient();

function phone() {
  const data = new Map<string, string>();
  const store: SecureStoreLike = {
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => void data.set(k, v),
    deleteItemAsync: async (k) => void data.delete(k),
  };
  return { data, store };
}

/** The app as it starts: nothing in memory. */
async function start(store: SecureStoreLike) {
  vi.resetModules();
  const m = await import("./unsavedCanvases");
  const { DraftHold } = await import("@cadenza/app-state");
  await Promise.all(["home", "work"].map((id) => m.loadUnsavedCanvases(store, id)));
  const typed = (source: string, body: string) => {
    const { unsavedCanvases: u } = m;
    u.shelve(u.owner(source), u.slot(), "new", { content: { title: "", body, files: [] }, hold: new DraftHold(client) });
  };
  const opened = (source: string) => m.unsavedCanvases.take(m.unsavedCanvases.owner(source), "new", client);
  return { ...m, typed, opened };
}

afterEach(() => void vi.resetModules());

it("is back after the app closed, in its own source only, and leaves the phone once saved", async () => {
  const { data, store } = phone();
  (await start(store)).typed("home", "half a plan");
  await flush();
  const app = await start(store);
  expect(app.opened("work")).toBeUndefined();
  const back = app.opened("home");
  expect(back?.content.body).toBe("half a plan");
  await flush();
  expect(data.has(unsavedCanvasKey("home"))).toBe(true);
  app.unsavedCanvases.done(app.unsavedCanvases.owner("home"), back?.slot ?? "");
  await flush();
  expect(data.size).toBe(0);
});

it("goes when the person leaves the source, and an editor still open writes nothing back", async () => {
  const { data, store } = phone();
  const app = await start(store);
  const owner = app.unsavedCanvases.owner("home");
  app.typed("home", "Ana's words");
  await flush();
  app.forgetUnsavedCanvases("home");
  const { DraftHold } = await import("@cadenza/app-state");
  const late = { content: { title: "", body: "Ana's late words", files: [] }, hold: new DraftHold(client) };
  expect(app.unsavedCanvases.shelve(owner, "s1", "new", late)).toBe(false);
  await flush();
  expect(data.size).toBe(0);
  expect((await start(store)).opened("home")).toBeUndefined();
});

it("is back on a phone, which has no Web Crypto", async () => {
  const { store } = phone();
  (await start(store)).typed("home", "last words");
  await flush();
  const app = await start(store);
  vi.stubGlobal("crypto", undefined);
  try {
    expect(app.opened("home")?.content.body).toBe("last words");
  } finally {
    vi.unstubAllGlobals();
  }
});

it("lists new canvases, one row each with its newest text, and not those of published ones", async () => {
  const app = await start(phone().store);
  const { unsavedCanvases: u } = app;
  const { DraftHold } = await import("@cadenza/app-state");
  // The library looks each time the text changes.
  const heard = vi.fn(() => void app.unsavedNewCanvases("home", client));
  app.onUnsavedChange(heard);
  const type = (slot: string, key: string, title: string) =>
    u.keep(u.owner("home"), key, { content: { title, body: "", files: [] }, error: undefined, hold: new DraftHold(client) }, slot);
  type("s1", "new", "First");
  type("s2", "d:d1", "Plan");
  type("s3", "a:t1", "Published");
  await flush();
  expect(heard).toHaveBeenCalled();
  expect(u.waiting(u.owner("home"), client)).toHaveLength(3);
  const at = expect.any(Number) as number;
  expect(app.unsavedNewCanvases("home", client)).toEqual([
    { title: "First", at },
    { draft: "d1", title: "Plan", at },
  ]);
  expect(app.unsavedNewCanvases("work", client)).toEqual([]);
});
