import { afterEach, expect, it, vi } from "vitest";
import { homeFetch, SentAway } from "./homeFetch";
import { onHttps, signInClient } from "./signInClient";

afterEach(() => {
  vi.unstubAllGlobals();
});

const sentTo = (to: string) => new SentAway(new URL(to));

it.each([
  ["Caddy", "http://cadenza.local", "https://cadenza.local/api/v1/version", "https://cadenza.local"],
  ["nginx, with its port", "http://nas.local", "https://nas.local:443/api/v1/version", "https://nas.local"],
  ["nginx on a port that takes https only", "http://nas.local:8443", "https://nas.local:8443/api/v1/version", "https://nas.local:8443"],
  ["https beside it on another port", "http://nas.local:8080", "https://nas.local:8443/", "https://nas.local:8443"],
  ["a full Tailscale name", "http://nas.tail1.ts.net", "https://nas.tail1.ts.net/api/v1/version", "https://nas.tail1.ts.net"],
  ["a server in a folder", "http://nas.local/cadenza", "https://nas.local/cadenza/api/v1/version", "https://nas.local/cadenza"],
])("finds the https address of a server behind %s", (_name, url, to, home) => {
  expect(onHttps(url, sentTo(to))).toBe(home);
});

it.each([
  ["another name", "http://nas.local", "https://other.example/"],
  ["the long name of a short one", "http://nas", "https://nas.tail1.ts.net/"],
  ["back to http", "https://nas.local", "http://nas.local/"],
  ["another port of the same kind", "http://nas.local", "http://nas.local:8080/"],
])("takes %s for another address", (_name, url, to) => {
  expect(onHttps(url, sentTo(to))).toBeUndefined();
});

it("is told of no other address by any other failure", () => {
  expect(onHttps("http://nas.local", new TypeError("no network"))).toBeUndefined();
});

it.each(["https://other.example/x", "https://nas.local/x"])("sends nothing on from http://nas.local to %s, and says why", async (to) => {
  const asked: string[] = [];
  vi.stubGlobal("fetch", async (at: string, init?: RequestInit) => {
    expect(init?.redirect).toBe("manual");
    asked.push(at);
    return new Response(null, { status: 308, headers: { location: to } });
  });
  const client = signInClient("http://nas.local");
  await expect(client.call("login", { body: { password: "p", device_name: "Phone" } })).rejects.toThrow(/sent the app to another address/);
  expect(asked).toEqual(["http://nas.local/api/v1/auth/login"]);
  // The next failure is its own.
  vi.stubGlobal("fetch", () => Promise.reject(new TypeError("no network")));
  await expect(client.call("version")).rejects.toThrow(/Can't reach/);
});

it("says that a source with a key was sent away too", async () => {
  const fetch = homeFetch(async () => new Response(null, { status: 302, headers: { location: "https://other.example/x" } }));
  await expect(fetch("https://nas.local/x")).rejects.toThrow(SentAway);
});
