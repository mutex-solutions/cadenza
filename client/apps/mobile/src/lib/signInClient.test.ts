import { afterEach, expect, it, vi } from "vitest";
import { homeFetch, SentAway } from "./homeFetch";
import { signInClient } from "./signInClient";

afterEach(() => {
  vi.unstubAllGlobals();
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
