import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { fakeLibrary, libItem, yourItem } from "../test/library.ts";
import { ownWork } from "./ownWork.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";
import { LibraryStore } from "./store.ts";

const NOW = 1_000_000;
const PUBLISHED = { artifact_id: "note", post_id: "p1", version: 1 };

/** A server that gives these answers, by the name of the call. */
function answering(out: Record<string, unknown>) {
  const call = vi.fn((name: string) => (out[name] instanceof Error ? Promise.reject(out[name]) : Promise.resolve(out[name])));
  return { baseUrl: "", call } as unknown as Client;
}

describe("what this device wrote", () => {
  const params = { params: { id: "d1" } };

  it("names a note once it is kept, and an artifact it renamed or put back", async () => {
    const mine = vi.fn();
    const { client } = ownWork(answering({ "draft-publish": PUBLISHED, "artifact-put-back": PUBLISHED }), mine);
    expect(await client.call("draft-publish", { ...params, query: { keep: true } })).toBe(PUBLISHED);
    await client.call("artifact-rename", { params: { id: "a1" }, body: { title: "New" } });
    await client.call("artifact-put-back", { params: { id: "a2" }, body: { version: 1, base_version: 2 } });
    expect(mine.mock.calls).toEqual([["note"], ["a1"], ["a2"]]);
  });

  it("names what was made from a template, and what an opened file or a saved copy became", async () => {
    const mine = vi.fn();
    const { client } = ownWork(answering({ "page-new": PUBLISHED, "artifact-file-open": { artifact_id: "copy" } }), mine);
    await client.call("page-new", { body: { template: "plan", data: {}, title: "Plan" } });
    await client.call("artifact-file-open", { body: { file: { sha256: "ab", name: "a.cadenza", size: 1, type: "" }, accept: true } });
    expect(mine.mock.calls).toEqual([["note"], ["copy"]]);
    // A file that was only looked at became nothing.
    const looked = ownWork(answering({ "artifact-file-open": {} }), mine);
    await looked.client.call("artifact-file-open", { body: { file: { sha256: "ab", name: "a.cadenza", size: 1, type: "" } } });
    expect(mine).toHaveBeenCalledTimes(2);
  });

  it("names nothing for a read, a refusal, or a note that has no words yet", async () => {
    const mine = vi.fn();
    const refused = new Error("no");
    const { client } = ownWork(answering({ "draft-publish": { artifact_id: "" }, "artifact-rename": refused }), mine);
    await client.call("thread-view", { params: { id: "a1" } });
    await client.call("draft-publish", params);
    await expect(client.call("artifact-rename", { params: { id: "a1" }, body: { title: "New" } })).rejects.toBe(refused);
    expect(mine).not.toHaveBeenCalled();
  });

  it("names what you accepted yourself, not what you declined or blocked", async () => {
    const mine = vi.fn();
    for (const [name, state] of [
      ["shared-decide", "accepted"],
      ["shared-decide", "declined"],
      ["share-link-accept", "accepted"],
    ] as const) {
      const { client } = ownWork(answering({ [name]: { id: `${name} ${state}`, state } }), mine);
      await (client.call as (name: string, o: object) => Promise<unknown>)(name, { ...params, body: {} });
    }
    expect(mine.mock.calls).toEqual([["shared-decide accepted"], ["share-link-accept accepted"]]);
  });

  it("knows a note the server keeps by itself by the draft saved here, and no other", async () => {
    const mine = vi.fn();
    const { client, own } = ownWork(answering({ "draft-save": { id: "d1", revision: 1 } }), mine);
    const kept = { seq: 1, kind: "draft.changed", at: 1, ref: "d1", thread: "note" };
    expect(own(kept)).toBeUndefined();
    await client.call("draft-save", { body: { title: "Note", body: "", files: [], revision: 0 } });
    expect(own(kept)).toBe("note");
    expect(own({ ...kept, thread: undefined })).toBeUndefined();
    expect(own({ ...kept, ref: "d2" })).toBeUndefined();
    expect(mine).not.toHaveBeenCalled();
  });

  it("knows a draft saved just before the app was loaded again, and not one from long ago", async () => {
    let text: string | undefined;
    const kept = { read: () => text, write: (t: string) => void (text = t) };
    let at = NOW;
    const load = (id: string) => ownWork(answering({ "draft-save": { id, revision: 1 } }), vi.fn(), kept, () => at);
    const news = (ref: string) => ({ seq: 1, kind: "draft.changed", at: 1, ref, thread: `note of ${ref}` });
    const save = { body: { title: "Note", body: "", files: [], revision: 0 } };
    await load("d1").client.call("draft-save", save);
    at += 6 * 60_000;
    await load("d2").client.call("draft-save", save);
    const { own } = load("");
    expect([own(news("d1")), own(news("d2")), own(news("d3"))]).toEqual(["note of d1", "note of d2", undefined]);
    at += 5 * 60_000;
    expect([own(news("d1")), own(news("d2"))]).toEqual([undefined, "note of d2"]);
    // The old one goes with the next save.
    await load("d3").client.call("draft-save", save);
    expect(Object.keys(JSON.parse(text ?? "") as object)).toEqual(["d2", "d3"]);
    text = "not ours";
    expect(own(news("d2"))).toBeUndefined();
  });
});

const ROWS = () => [libItem("agent", { updated_at: 900 }), yourItem("mid", { updated_at: 500 }), yourItem("low", { updated_at: 100 })];
const ids = (rows: { id: string }[] | undefined) => rows?.map((r) => r.id);

describe("an own row in the list", () => {
  it("web: is in the list at once, and what others added waits", async () => {
    const server = fakeLibrary(ROWS());
    const store = new LibraryStore({ client: server.client, now: () => NOW });
    await store.reload();
    server.rows.push(yourItem("note", { updated_at: 950 }), libItem("theirs", { updated_at: 960 }));
    store.changed("note");
    await store.reload();
    expect(ids(store.getState().items)).toEqual(["agent", "note", "mid", "low"]);
    expect(ids(store.getState().view.waiting)).toEqual(["theirs"]);
    store.stop();
  });

  it("web: takes a row out from behind the button when its news came first", async () => {
    const server = fakeLibrary(ROWS());
    const store = new LibraryStore({ client: server.client, now: () => NOW });
    await store.reload();
    server.rows.push(yourItem("note", { updated_at: 950 }));
    await store.reload();
    expect(ids(store.getState().view.waiting)).toEqual(["note"]);
    store.changed("note");
    await store.reload();
    expect(ids(store.getState().view.waiting)).toEqual([]);
    expect(ids(store.getState().items)).toContain("note");
    store.stop();
  });

  it("web: stands above everything older in one flat list", async () => {
    const server = fakeLibrary(ROWS());
    const store = new LibraryStore({ client: server.client, now: () => NOW, groupBy: "none" });
    await store.reload();
    server.rows.push(yourItem("note", { updated_at: 950 }));
    store.changed("note");
    await store.reload();
    expect(ids(store.getState().items)).toEqual(["note", "agent", "mid", "low"]);
    store.stop();
  });

  it("web: a late word of an own note doesn't bring back what you deleted", async () => {
    const server = fakeLibrary(ROWS());
    const store = new LibraryStore({ client: server.client, now: () => NOW });
    await store.reload();
    store.removed("mid");
    store.changed("mid");
    await store.reload();
    expect(ids(store.getState().items)).toEqual(["agent", "low"]);
    store.stop();
  });

  function phone() {
    const home = fakeLibrary(ROWS());
    const work = fakeLibrary(ROWS());
    const connections = Object.entries({ home, work }).map(([id, s]) => ({
      source: { id, name: id, url: `https://${id}`, addedAt: 0 },
      client: s.client,
    }));
    const store = new SourcesLibraryStore({ connections, now: () => NOW, pageSize: 2 });
    const lib = (id: string) => store.getState().libs.find((l) => l.source.id === id);
    return { home, work, store, lib };
  }

  it("phone: is in its own source's list at once; the same id on another source waits", async () => {
    const t = phone();
    await t.store.refresh();
    for (const s of [t.home, t.work]) s.rows.push(yourItem("note", { updated_at: 950 }));
    await t.store.reload("home", "note");
    await t.store.reload("work");
    expect(ids(t.lib("home")?.items)).toEqual(["agent", "note", "mid"]);
    expect(ids(t.lib("home")?.view?.waiting)).toEqual([]);
    expect(ids(t.lib("work")?.view?.waiting)).toEqual(["note"]);
  });

  it("phone: a new version of an own note from below the loaded pages comes up without the button", async () => {
    const t = phone();
    await t.store.refresh();
    t.home.put("low", { updated_at: 950 });
    await t.store.reload("home", "low");
    expect(ids(t.lib("home")?.items)).toContain("low");
    expect(ids(t.lib("home")?.view?.waiting)).toEqual([]);
  });

  it("phone: stands above everything older in one flat list, also in a search", async () => {
    const t = phone();
    t.store.setGroupBy("none");
    await t.store.refresh();
    t.home.rows.push(yourItem("note", { updated_at: 950 }));
    await t.store.reload("home", "note");
    expect(ids(t.lib("home")?.items)?.[0]).toBe("note");
  });

  it("phone: a late word of an own note doesn't bring back what you deleted", async () => {
    const t = phone();
    await t.store.refresh();
    t.store.removed("home", "mid");
    await t.store.reload("home", "mid");
    expect(ids(t.lib("home")?.items)).not.toContain("mid");
  });
});
