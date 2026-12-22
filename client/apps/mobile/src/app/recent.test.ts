import { describe, expect, it, vi } from "vitest";
import { parseRecent } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { STORE_KEYS } from "../lib/storeKeys";
import { forgetSource, linkTitle, pageTitle, phoneRecent } from "./recent";

const memory = (data: Record<string, string> = {}) => ({
  data,
  getItemAsync: async (k: string) => data[k] ?? null,
  setItemAsync: async (k: string, v: string) => void (data[k] = v),
  deleteItemAsync: async (k: string) => void delete data[k],
});
const flush = () => new Promise((r) => setTimeout(r, 0));

describe("phoneRecent", () => {
  it("keeps the list in the secure store", async () => {
    const store = memory({
      [STORE_KEYS.recent]: JSON.stringify([{ url: "https://a/p/x", kind: "public", title: "X", where: "a", openedAt: 1 }]),
    });
    const recent = phoneRecent(store);
    await flush();
    expect(recent.getState().entries.map((e) => e.title)).toEqual(["X"]);
    recent.opened({ url: "https://a/s/y", kind: "shared", title: "Y", where: "a" });
    await flush();
    expect(parseRecent(store.data[STORE_KEYS.recent]).map((e) => e.title)).toEqual(["Y", "X"]);
  });
});

describe("forgetSource", () => {
  it("drops what was opened on that source, and keeps the rest", async () => {
    const at = (source: string) => ({
      url: `https://${source}/a/1`,
      kind: "artifact",
      title: source,
      where: source,
      source,
      id: "1",
      openedAt: 1,
    });
    const link = { url: "https://a/p/x", kind: "public", title: "X", where: "a", openedAt: 1 };
    const store = memory({ [STORE_KEYS.recent]: JSON.stringify([at("home"), at("work"), link]) });
    const recent = phoneRecent(store);
    await flush();
    forgetSource(recent, "home");
    await flush();
    expect(parseRecent(store.data[STORE_KEYS.recent]).map((e) => e.title)).toEqual(["work", "X"]);
  });
});

describe("pageTitle", () => {
  it("reads a public page's title", () => {
    expect(pageTitle("<head><title>Q3 &amp; Q4 &#39;plan&#39; · Cadenza</title></head>")).toBe("Q3 & Q4 'plan'");
    expect(pageTitle("<title>Something else</title>")).toBe("");
  });
});

describe("linkTitle", () => {
  const html = (body: string, ok = true) => vi.fn(async () => ({ ok, text: async () => body }) as unknown as Response);
  it("asks a signed-in source on the link's host first", async () => {
    const call = vi.fn(async () => ({ title: "Plan" }));
    const fetch = html("");
    const title = await linkTitle("https://c.example.com/s/abc", {
      clientFor: (host) => (host === "c.example.com" ? ({ call } as unknown as Client) : undefined),
      fetch,
    });
    expect(title).toBe("Plan");
    expect(call).toHaveBeenCalledWith("link-resolve", { query: { url: "https://c.example.com/s/abc" } });
    expect(fetch).not.toHaveBeenCalled();
  });
  it("reads a public page itself, without cookies, when no source knows it", async () => {
    const fetch = html("<title>Release notes · Cadenza</title>");
    expect(await linkTitle("https://other.example/p/rel", { clientFor: () => undefined, fetch })).toBe("Release notes");
    expect(fetch).toHaveBeenCalledWith("https://other.example/p/rel", expect.objectContaining({ credentials: "omit" }));
  });
  it("gives up quietly: a /s/ page it can't read, a failed page, an error", async () => {
    expect(await linkTitle("https://other.example/s/x", { clientFor: () => undefined, fetch: html("<title>T · Cadenza</title>") })).toBe(
      "",
    );
    expect(
      await linkTitle("https://other.example/p/x", { clientFor: () => undefined, fetch: html("<title>T · Cadenza</title>", false) }),
    ).toBe("");
    const fail = vi.fn(async () => Promise.reject(new Error("offline")));
    expect(await linkTitle("https://other.example/p/x", { clientFor: () => undefined, fetch: fail as unknown as typeof fetch })).toBe("");
  });
});
