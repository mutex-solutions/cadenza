import { describe, expect, it, vi } from "vitest";
import { parseRecent } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { STORE_KEYS } from "../lib/storeKeys";
import { linkTitle, pageTitle, phoneRecent } from "./recent";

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

describe("pageTitle", () => {
  it("reads a public page's title", () => {
    expect(pageTitle("<head><title>Q3 &amp; Q4 &#39;plan&#39; · Cadenza</title></head>")).toBe("Q3 & Q4 'plan'");
    expect(pageTitle("<title>Something else</title>")).toBe("");
  });
});

describe("linkTitle", () => {
  /** The web: where an address is sent on to, and what is asked and read. */
  function web(page: string, to: Record<string, string> = {}) {
    const [asked, read]: [string[], string[]] = [[], []];
    const fetch: typeof globalThis.fetch = async (input, init) => {
      asked.push(String(input));
      expect(init).toMatchObject({ redirect: "manual", credentials: "omit" });
      const location = to[String(input)];
      return location ? new Response(null, { status: 302, headers: { location } }) : new Response("<", { status: 206 });
    };
    return { asked, read, o: { clientFor: () => undefined, fetch, read: async (at: string) => (read.push(at), page) } };
  }
  const PAGE = "<title>Release notes · Cadenza</title>";

  it("asks a signed-in source on the link's host first", async () => {
    const call = vi.fn(async () => ({ title: "Plan" }));
    const { asked, o } = web("");
    const clientFor = (host: string) => (host === "c.example.com" ? ({ call } as unknown as Client) : undefined);
    expect(await linkTitle("https://c.example.com/s/abc", { ...o, clientFor })).toBe("Plan");
    expect(call).toHaveBeenCalledWith("link-resolve", { query: { url: "https://c.example.com/s/abc" } });
    expect(asked).toEqual([]);
  });
  it("reads a public page itself, from where its link is sent on to, when no source knows it", async () => {
    const { read, o } = web(PAGE, { "https://other.example/p/rel": "https://new.example/p/rel" });
    expect(await linkTitle("https://other.example/p/rel", o)).toBe("Release notes");
    expect(await linkTitle("http://192.168.1.5:7380/p/rel", o)).toBe("Release notes");
    expect(read).toEqual(["https://new.example/p/rel", "http://192.168.1.5:7380/p/rel"]);
  });
  it("asks nothing of this phone, nor of the network around it for a page from the internet", async () => {
    const from = "https://other.example/p/x";
    for (const to of ["http://127.0.0.1:8081/reboot", "http://[::ffff:0:0]/x", "http://192.168.1.1/reboot", "http://nas.local/x"]) {
      const { asked, read, o } = web(PAGE, { [from]: to });
      expect(await linkTitle(from, o)).toBe("");
      expect(asked).toEqual([from]);
      expect(read).toEqual([]);
    }
    const { asked, o } = web(PAGE);
    expect(await linkTitle("http://localhost:8081/p/x", o)).toBe("");
    expect(asked).toEqual([]);
  });
  it("gives up quietly: a /s/ page it can't read, a page without a title, an error", async () => {
    expect(await linkTitle("https://other.example/s/x", web(PAGE).o)).toBe("");
    expect(await linkTitle("https://other.example/p/x", web("").o)).toBe("");
    const fail = async () => Promise.reject(new Error("offline"));
    expect(await linkTitle("https://other.example/p/x", { ...web(PAGE).o, fetch: fail })).toBe("");
    expect(await linkTitle("https://other.example/p/x", { ...web(PAGE).o, read: fail })).toBe("");
  });
});
