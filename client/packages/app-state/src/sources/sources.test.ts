import { describe, expect, it } from "vitest";
import {
  HOSTED_API_URL,
  HOSTED_LINK_HOST,
  HOSTED_URL,
  addSource,
  defaultName,
  orderSources,
  parseSources,
  removeSource,
  renameSource,
  serializeSources,
  sourceApiUrl,
  sourceForUrl,
  sourceId,
  type Source,
} from "./sources.ts";

const src = (url: string, addedAt: number, name = "x"): Source => ({ id: sourceId(url), name, url, addedAt });

describe("sourceId and defaultName", () => {
  it.each([
    ["https://Cadenza.Home.lan", "cadenza.home.lan", "Home"],
    ["https://box:8443/base", "box:8443", "Box"],
    [HOSTED_URL, "cadenza.mutex.solutions", "Mutex"],
    ["http://192.168.1.5:8080", "192.168.1.5:8080", "192.168.1.5"],
    ["https://acme.example.com", "acme.example.com", "Acme"],
  ])("%s → %s, %s", (url, id, name) => {
    expect(sourceId(url)).toBe(id);
    expect(defaultName(url)).toBe(name);
  });
});

describe("addSource", () => {
  it("checks the address and names it", () => {
    const r = addSource([], "cadenza.home.lan/", 5);
    expect(r).toEqual({
      ok: true,
      list: [{ id: "cadenza.home.lan", name: "Home", url: "https://cadenza.home.lan", addedAt: 5 }],
      source: { id: "cadenza.home.lan", name: "Home", url: "https://cadenza.home.lan", addedAt: 5 },
    });
  });
  it("keeps a given name", () => {
    const r = addSource([], HOSTED_URL, 1, " Work ");
    expect(r.ok && r.source.name).toBe("Work");
  });
  it.each([
    ["http://cz.example.com", /https/],
    ["https://cadenza.home.lan", /already in your list/],
  ])("refuses %s", (url, err) => {
    const r = addSource([src("https://cadenza.home.lan", 1)], url, 2);
    expect(r.ok).toBe(false);
    expect(!r.ok && r.error).toMatch(err);
  });
});

describe("rename, remove, order, find", () => {
  const list = [src("https://b.example", 3), src(HOSTED_URL, 2), src("https://own.example", 1), src("https://a.example", 4)];
  it("orders your server, then the hosted one, then by when added", () => {
    expect(orderSources(list).map((s) => s.id)).toEqual(["own.example", "cadenza.mutex.solutions", "b.example", "a.example"]);
    expect(orderSources([])).toEqual([]);
  });
  it("renames, ignoring a blank name", () => {
    expect(renameSource(list, "a.example", "  Acme ").find((s) => s.id === "a.example")?.name).toBe("Acme");
    expect(renameSource(list, "a.example", "  ")).toBe(list);
  });
  it("removes", () => {
    expect(removeSource(list, "a.example").map((s) => s.id)).not.toContain("a.example");
  });
  it("finds the source of a link", () => {
    expect(sourceForUrl(list, "https://b.example/a/abcd")?.id).toBe("b.example");
    expect(sourceForUrl(list, "https://c.example/a/abcd")).toBeUndefined();
  });
});

describe("storage", () => {
  it("round-trips", () => {
    const list = [src("https://b.example", 3, "B")];
    expect(parseSources(serializeSources(list))).toEqual(list);
  });
  it.each([null, "", "{", "{}", '[{"id":1}]'])("reads %j as nothing", (text) => {
    expect(parseSources(text)).toEqual([]);
  });
});

describe("the hosted service (ADR-0020, split)", () => {
  it("is known by its web address and called at its API host", () => {
    expect(HOSTED_URL).toBe("https://cadenza.mutex.solutions");
    expect(HOSTED_API_URL).toBe("https://cadenza-api.mutex.solutions");
    expect(sourceApiUrl(HOSTED_URL)).toBe(HOSTED_API_URL);
    expect(sourceApiUrl(HOSTED_API_URL)).toBe(HOSTED_API_URL);
    expect(sourceApiUrl("https://cadenza.home.lan")).toBe("https://cadenza.home.lan");
  });

  it("is one source on either host", () => {
    expect(sourceId(HOSTED_API_URL)).toBe(HOSTED_LINK_HOST);
    expect(defaultName(HOSTED_API_URL)).toBe("Mutex");
    const typed = addSource([], "cadenza-api.mutex.solutions", 1);
    expect(typed.ok && typed.source).toEqual({ id: HOSTED_LINK_HOST, name: "Mutex", url: HOSTED_URL, addedAt: 1 });
    const added = addSource([], HOSTED_URL, 1);
    if (!added.ok) throw new Error(added.error);
    expect(addSource(added.list, HOSTED_API_URL, 2)).toEqual({ ok: false, error: "That source is already in your list." });
  });

  it("opens links on its web host, and on its API host, in the hosted source", () => {
    const hosted = src(HOSTED_URL, 1);
    const list = [src("https://cadenza.home.lan", 0), hosted];
    expect(sourceForUrl(list, "https://cadenza.mutex.solutions/a/abcd1234")).toBe(hosted);
    expect(sourceForUrl(list, "https://cadenza.mutex.solutions/s/onboarding")).toBe(hosted);
    expect(sourceForUrl(list, "https://cadenza-api.mutex.solutions/p/pub12345")).toBe(hosted);
  });

  it("keeps a source saved before the split, and shows one saved by its API address by the web address", () => {
    const before = [{ id: HOSTED_LINK_HOST, name: "Mutex", url: HOSTED_URL, addedAt: 1 }];
    expect(parseSources(serializeSources(before))).toEqual(before);
    const byApi = [{ id: HOSTED_LINK_HOST, name: "Work", url: HOSTED_API_URL, addedAt: 1 }];
    expect(parseSources(serializeSources(byApi))).toEqual([{ id: HOSTED_LINK_HOST, name: "Work", url: HOSTED_URL, addedAt: 1 }]);
  });
});
