import { describe, expect, it } from "vitest";
import { HOSTED_LINK_HOST, HOSTED_URL, isHostedAddress, sourceId } from "./address.ts";
import {
  addSource,
  defaultName,
  moveSource,
  orderSources,
  parseSources,
  removeSource,
  renameSource,
  serializeSources,
  sourceForUrl,
  type Source,
} from "./sources.ts";
import { sourceHint } from "./sourceWords.ts";

const src = (url: string, addedAt: number, name = "x"): Source => ({ id: sourceId(url), name, url, addedAt });

describe("sourceId and defaultName", () => {
  it.each([
    ["https://Cadenza.Home.lan", "cadenza.home.lan", "Home"],
    ["https://box:8443/base", "box:8443", "Box"],
    [HOSTED_URL, "cadenza.mutex.solutions", "Cadenza Hosted"],
    ["http://192.168.1.5:8080", "192.168.1.5:8080", "192.168.1.5"],
    ["https://acme.example.com", "acme.example.com", "Acme"],
  ])("%s → %s, %s", (url, id, name) => {
    expect(sourceId(url)).toBe(id);
    expect(defaultName(url)).toBe(name);
  });
});

describe("a source whose server moved", () => {
  const old = { id: "old.example", name: "Old", url: "https://old.example", addedAt: 1 };
  const moved = moveSource(old, "https://notes.example.com");
  it("keeps its id and what it was added as, also when it moves again or back", () => {
    expect(moved).toEqual({ ...old, url: "https://notes.example.com", addedAs: old.url });
    expect(moveSource(moved, "https://third.example")).toEqual({ ...moved, url: "https://third.example" });
    expect(moveSource(moved, old.url)).toEqual(old);
    expect(moveSource({ ...old, url: "http://old.example" }, old.url)).toEqual(old);
    expect(parseSources(serializeSources([moved]))).toEqual([moved]);
  });
  it("is found by both addresses, the one it is at first", () => {
    const next = { ...old, id: "old.example.2" };
    expect(sourceForUrl([moved], "https://notes.example.com/a/1")).toBe(moved);
    expect(sourceForUrl([moved], "https://old.example/a/1")).toBe(moved);
    expect(sourceForUrl([moved, next], "https://old.example/a/1")).toBe(next);
  });
  it("leaves its old address to another server, and its new one to nobody", () => {
    const other = addSource([moved], "https://old.example", 2);
    expect(other.ok && other.source).toMatchObject({ id: "old.example.2", url: "https://old.example" });
    expect(addSource([moved], "https://notes.example.com", 2).ok).toBe(false);
  });
  it("is told apart by the address it is at", () => {
    expect(sourceHint([moved, { id: "x", name: "Old" }], moved)).toBe("notes.example.com");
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
  it("tells a second server on one host apart by its port, and two hosts with one first word by the host", () => {
    const first = addSource([], "http://localhost:8080", 1);
    const second = addSource(first.ok ? first.list : [], "http://localhost:9090", 2);
    expect(first.ok && first.source.name).toBe("Localhost");
    expect(second.ok && second.source.name).toBe("Localhost:9090");
    const byIp = addSource([src("http://192.168.1.5:8080", 1, "192.168.1.5")], "http://192.168.1.5:9090", 2);
    expect(byIp.ok && byIp.source.name).toBe("192.168.1.5:9090");
    const byHost = addSource([src("https://cadenza.home.lan", 1, "Home")], "https://home.example.com", 2);
    expect(byHost.ok && byHost.source.name).toBe("home.example.com");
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
  it("renames a hosted source still called by the old default, and keeps a chosen name", () => {
    const stored = (name: string) => serializeSources([{ id: HOSTED_LINK_HOST, name, url: HOSTED_URL, addedAt: 1 }]);
    expect(parseSources(stored("Mutex"))[0]?.name).toBe("Cadenza Hosted");
    expect(parseSources(stored("Work"))[0]?.name).toBe("Work");
  });
  it.each([null, "", "{", "{}", '[{"id":1}]'])("reads %j as nothing", (text) => {
    expect(parseSources(text)).toEqual([]);
  });
});

describe("the hosted service", () => {
  it("is one address for the app, the API and links", () => {
    expect(HOSTED_URL).toBe("https://cadenza.mutex.solutions");
    expect(sourceId(HOSTED_URL)).toBe(HOSTED_LINK_HOST);
    expect(defaultName(HOSTED_URL)).toBe("Cadenza Hosted");
    const typed = addSource([], "cadenza.mutex.solutions", 1);
    expect(typed.ok && typed.source).toEqual({ id: HOSTED_LINK_HOST, name: "Cadenza Hosted", url: HOSTED_URL, addedAt: 1 });
    if (!typed.ok) throw new Error(typed.error);
    expect(addSource(typed.list, HOSTED_URL, 2)).toEqual({ ok: false, error: "That source is already in your list." });
  });

  it("is known by its host, whatever the port", () => {
    expect(isHostedAddress(HOSTED_URL)).toBe(true);
    expect(isHostedAddress("https://Cadenza.Mutex.Solutions:8443/a/abcd1234")).toBe(true);
    expect(isHostedAddress("https://cadenza.home.lan")).toBe(false);
    expect(isHostedAddress("https://cadenza.mutex.solutions.evil.example")).toBe(false);
    expect(isHostedAddress("not an address")).toBe(false);
  });

  it("opens its links in the hosted source", () => {
    const hosted = src(HOSTED_URL, 1);
    const list = [src("https://cadenza.home.lan", 0), hosted];
    expect(sourceForUrl(list, "https://cadenza.mutex.solutions/a/abcd1234")).toBe(hosted);
    expect(sourceForUrl(list, "https://cadenza.mutex.solutions/p/pub12345")).toBe(hosted);
  });
});

describe("sourceHint", () => {
  it("gives the address only when another source has the same name", () => {
    const a = { id: "192.168.1.5:8080", name: "Cadenza" };
    const b = { id: "192.168.1.5:9090", name: "Cadenza" };
    const c = { id: "work.test", name: "Work" };
    const list = [a, b, c];
    expect(sourceHint(list, a)).toBe("192.168.1.5:8080");
    expect(sourceHint(list, b)).toBe("192.168.1.5:9090");
    expect(sourceHint(list, c)).toBeUndefined();
  });
});

it("only distinguishes exact display names and uses just the current host and port", () => {
  const s = { id: "old.test", name: "Home", url: "https://now.test:9010/path?view=2#part" };
  expect(sourceHint([s], s)).toBeUndefined();
  expect(sourceHint([s, { id: "other", name: "Home " }], s)).toBeUndefined();
  expect(sourceHint([s, { id: "other", name: "home" }], s)).toBeUndefined();
  expect(sourceHint([s, { id: "other", name: "Home" }], s)).toBe("now.test:9010");
});

it("gives no address when the only one known holds more than a host and a port", () => {
  const twin = { id: "other", name: "Home" };
  for (const host of ["home.test/path", "home.test?key=1", "home.test#part", "me@home.test"]) {
    const kept = { id: "old", name: "Home", host };
    expect(sourceHint([twin, kept], kept)).toBeUndefined();
    const named = { id: host, name: "Home" };
    expect(sourceHint([twin, named], named)).toBeUndefined();
  }
  const odd = { id: "old", name: "Home", url: "not an address" };
  expect(sourceHint([twin, odd], odd)).toBeUndefined();
});
