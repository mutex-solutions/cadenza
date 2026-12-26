// A pull to refresh while a source gives no answer at all: the request neither succeeds nor fails.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { libItem } from "../test/library.ts";
import { PULL_WAIT_MS } from "./pullWait.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";

/** A source whose library answers wait, while it hangs, until they are let go. */
function source(id: string, items: LibraryItem[]) {
  const waiting: (() => void)[] = [];
  const s = { items, hangs: false, answer: () => waiting.splice(0).forEach((go) => go()) };
  const call = async (name: string) => {
    if (name !== "library") return { machines: [] };
    if (s.hangs) await new Promise<void>((go) => waiting.push(go));
    return { items: s.items, as_of: 1 };
  };
  const client = { baseUrl: "", call, url: () => "", authHeaders: () => ({}) } as unknown as Client;
  return Object.assign(s, { conn: { source: { id, name: id, url: `https://${id}`, addedAt: 0 }, client } });
}

describe("a pull that a source doesn't answer", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  async function pulled() {
    const home = source("home", [libItem("a1")]);
    const work = source("work", [libItem("b1")]);
    const s = new SourcesLibraryStore({ connections: [home.conn, work.conn] });
    await s.reload();
    home.hangs = true;
    void s.refresh();
    await vi.advanceTimersByTimeAsync(0);
    const lib = (id: string) => s.getState().libs.find((l) => l.source.id === id);
    return { s, home, lib };
  }

  it("ends after a while, says which source is away and keeps its rows", async () => {
    const { s, lib } = await pulled();
    expect(s.getState().refreshing).toBe(true);
    await vi.advanceTimersByTimeAsync(PULL_WAIT_MS);
    expect(s.getState()).toMatchObject({ refreshing: false, pullMissed: true, loading: false });
    expect(lib("home")).toMatchObject({ reachable: false });
    expect(lib("home")?.items.map((i) => i.id)).toEqual(["a1"]);
    expect(lib("work")).toMatchObject({ reachable: true });
  });

  it("still takes the answer when it comes later", async () => {
    const { s, home, lib } = await pulled();
    await vi.advanceTimersByTimeAsync(PULL_WAIT_MS);
    home.items = [libItem("a1", { title: "Renamed" })];
    home.answer();
    await vi.advanceTimersByTimeAsync(0);
    expect(lib("home")).toMatchObject({ reachable: true });
    expect(lib("home")?.items[0]?.title).toBe("Renamed");
    expect(s.getState().refreshing).toBe(false);
  });

  it("calls no source away that a live change asked again meanwhile", async () => {
    const { s, lib } = await pulled();
    void s.reload("home");
    await vi.advanceTimersByTimeAsync(PULL_WAIT_MS);
    expect(s.getState()).toMatchObject({ refreshing: false, pullMissed: true });
    expect(lib("home")).toMatchObject({ reachable: true });
  });
});
