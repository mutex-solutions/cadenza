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

  it("reads what another device read, up to the change that one saw", async () => {
    const { server, store, row } = await setup();
    const at = row("a2")!.updated_at;
    server.meanwhile = () => store.markSeen("home", "a2", at);
    await store.reload();
    expect(row("a2")?.unread).toBe(false);
    server.put("a2", { unread: true, updated_at: at + 1 });
    await store.reload();
    expect(row("a2")?.unread).toBe(true);
    server.meanwhile = undefined;
    store.markSeen("home", "a2", at);
    expect(row("a2")?.unread).toBe(true);
    store.markSeen("home", "a2", at + 1);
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

describe("the end of the list, reached twice before its next page is here", () => {
  const rows = Array.from({ length: 8 }, (_, n) => libItem(`a${n}`, { updated_at: NOW - n }));

  it("asks for the page once, so a late second answer can't set the list back to an earlier page", async () => {
    const { client } = fakeLibrary(rows);
    const call = client.call.bind(client) as (n: string, o?: { query?: { cursor?: string } }) => Promise<unknown>;
    const late: (() => void)[] = [];
    let asked = 0;
    (client as { call: unknown }).call = async (n: string, o?: { query?: { cursor?: string } }) => {
      const answer = await call(n, o);
      if (o?.query?.cursor === "after:a1" && ++asked === 2) await new Promise<void>((go) => late.push(go));
      return answer;
    };
    const store = new SourcesLibraryStore({ connections: [{ source: HOME, client }], now: () => NOW, pageSize: 2 });
    store.setGroupBy("none");
    await store.refresh();
    const shown = () => store.getState().libs[0]?.items.length;
    const first = store.loadMore("home");
    const second = store.loadMore("home");
    await first;
    await store.loadMore("home");
    late.forEach((go) => go());
    await second;
    expect(shown()).toBe(6);
    // The phone's list asks again only after it grew: a page that adds nothing would end it here.
    await store.loadMore("home");
    expect(shown()).toBe(8);
    expect(asked).toBe(1);
  });

  it("asks again when the page could not be fetched", async () => {
    const server = fakeLibrary(rows);
    const store = new SourcesLibraryStore({ connections: [{ source: HOME, client: server.client }], now: () => NOW, pageSize: 2 });
    // One flat list: no session asks for rows of its own, so only the page counts.
    store.setGroupBy("none");
    await store.refresh();
    server.fail = new ApiError("internal", "Broken", 500);
    await store.loadMore("home");
    server.fail = undefined;
    await store.loadMore("home");
    expect(store.getState().libs[0]?.items).toHaveLength(4);
    expect(server.asked.filter((q) => q.cursor === "after:a1")).toHaveLength(2);
  });
});
