// An answer the phone asked for before you did something must not undo it on screen.
import { describe, expect, it } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import { fakeLibrary, libItem } from "../test/library.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";

const HOME = { id: "home", name: "Home", url: "http://cz.local", addedAt: 0 };
const NOW = 1_800_000_000_000;

async function setup() {
  const server = fakeLibrary([1, 2, 3].map((n) => libItem(`a${n}`, { unread: true, updated_at: NOW - n * 1000 })));
  const { client } = server;
  const call = client.call.bind(client) as (n: string, o?: { params?: { id: string } }) => Promise<unknown>;
  (client as { call: unknown }).call = async (n: string, o?: { params?: { id: string } }) => {
    if (n === "star" && o?.params) return server.put(o.params.id, { starred: true });
    return call(n, o);
  };
  const store = new SourcesLibraryStore({ connections: [{ source: HOME, client }], now: () => NOW });
  await store.refresh();
  const row = (id: string) => store.getState().libs[0]?.items.find((i) => i.id === id);
  return { server, store, row };
}

describe("an answer from before what you did", () => {
  it("doesn't mark an artifact new again after you opened it", async () => {
    const { server, store, row } = await setup();
    server.meanwhile = () => store.markSeen("home", "a2");
    await store.reload();
    expect(row("a2")?.unread).toBe(false);
  });

  it.each(["before a reload", "during one that fails"])("is not held against a later version of what you opened %s", async (when) => {
    const { server, store, row } = await setup();
    if (when === "before a reload") store.markSeen("home", "a2");
    else {
      server.meanwhile = () => store.markSeen("home", "a2");
      server.fail = new ApiError("offline", "Can't reach", 0);
      await store.reload();
      server.meanwhile = undefined;
      server.fail = undefined;
    }
    server.put("a2", { unread: true, title: "Second version" });
    await store.reload();
    expect(row("a2")).toMatchObject({ unread: true, title: "Second version" });
  });

  it("doesn't take a star away", async () => {
    const { server, store, row } = await setup();
    let once = true;
    server.meanwhile = () => {
      if (once) void store.star("home", "a2", true);
      once = false;
    };
    await store.reload();
    expect(row("a2")?.starred).toBe(true);
  });
});
