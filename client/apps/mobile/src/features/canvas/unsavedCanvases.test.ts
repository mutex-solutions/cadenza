// Canvas text on the phone when the app closes and starts again.
import { createClient } from "@cadenza/app-transport";
import { DraftHold } from "@cadenza/app-state";
import { expect, it, vi } from "vitest";
import type { SecureStoreLike } from "../../lib/session";
import { unsavedCanvasKey } from "../../lib/storeKeys";
import { newUnsavedCanvases } from "./unsavedCanvases";

vi.mock("../../native/randomBytes", () => ({ randomBytes: (n: number) => new Uint8Array(n) }));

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
  const m = newUnsavedCanvases();
  await Promise.all(["home", "work"].map((id) => m.loadUnsavedCanvases(store, id)));
  const typed = (source: string, body: string) => {
    const { unsavedCanvases: u } = m;
    u.shelve(u.owner(source), u.slot(), "new", { content: { title: "", body, files: [] }, hold: new DraftHold(client) });
  };
  const opened = (source: string) => m.unsavedCanvases.take(m.unsavedCanvases.owner(source), "new", client);
  return { ...m, typed, opened };
}

it("is back after the app closed, in its own source only, and leaves the phone once saved", async () => {
  const { data, store } = phone();
  const first = await start(store);
  first.typed("home", "half a plan");
  await first.canvasesSaved("home");
  const app = await start(store);
  expect(app.opened("work")).toBeUndefined();
  const back = app.opened("home");
  expect(back?.content.body).toBe("half a plan");
  expect(data.has(unsavedCanvasKey("home"))).toBe(true);
  app.unsavedCanvases.done(app.unsavedCanvases.owner("home"), back?.slot ?? "");
  await app.canvasesSaved("home");
  expect(data.size).toBe(0);
});

it("goes when the person leaves the source, and an editor still open writes nothing back", async () => {
  const { data, store } = phone();
  const app = await start(store);
  const owner = app.unsavedCanvases.owner("home");
  app.typed("home", "Ana's words");
  await app.canvasesSaved("home");
  await app.forgetUnsavedCanvases("home");
  const late = { content: { title: "", body: "Ana's late words", files: [] }, hold: new DraftHold(client) };
  expect(app.unsavedCanvases.shelve(owner, "s1", "new", late)).toBe(false);
  expect(data.size).toBe(0);
  expect((await start(store)).opened("home")).toBeUndefined();
});

it("is back on a phone, which has no Web Crypto", async () => {
  const { store } = phone();
  const first = await start(store);
  first.typed("home", "last words");
  await first.canvasesSaved("home");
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
  // The library looks each time the text changes.
  const heard = vi.fn(() => void app.unsavedNewCanvases("home", client));
  app.onUnsavedChange(heard);
  const type = (slot: string, key: string, title: string) =>
    u.keep(u.owner("home"), key, { content: { title, body: "", files: [] }, error: undefined, hold: new DraftHold(client) }, slot);
  type("s1", "new", "First");
  type("s2", "d:d1", "Plan");
  type("s3", "a:t1", "Published");
  await app.canvasesSaved("home");
  expect(heard).toHaveBeenCalled();
  expect(u.waiting(u.owner("home"), client)).toHaveLength(3);
  const at = expect.any(Number) as number;
  expect(app.unsavedNewCanvases("home", client)).toEqual([
    { title: "First", at },
    { draft: "d1", title: "Plan", at },
  ]);
  expect(app.unsavedNewCanvases("work", client)).toEqual([]);
});
