import { describe, expect, it } from "vitest";
import { checkServerUrl, isPrivateHost } from "./url.ts";

describe("checkServerUrl", () => {
  it("accepts https and adds it when missing", () => {
    expect(checkServerUrl(" cz.example.com/ ")).toEqual({ ok: true, url: "https://cz.example.com" });
    expect(checkServerUrl("https://cz.example.com:8443/base/")).toEqual({ ok: true, url: "https://cz.example.com:8443/base" });
  });
  it("adds http to a bare private or LAN address, with the warning", () => {
    expect(checkServerUrl("192.168.1.20:8080")).toMatchObject({ ok: true, url: "http://192.168.1.20:8080" });
    expect(checkServerUrl("localhost:7380")).toMatchObject({ ok: true, url: "http://localhost:7380" });
    const home = checkServerUrl("home.local");
    expect(home).toMatchObject({ ok: true, url: "http://home.local" });
    expect(home.ok && home.warning).toMatch(/isn't encrypted/);
    expect(checkServerUrl("cadenza.example.com")).toEqual({ ok: true, url: "https://cadenza.example.com" });
    expect(checkServerUrl("https://192.168.1.20")).toEqual({ ok: true, url: "https://192.168.1.20" });
  });
  it.each([
    "http://localhost:8080",
    "http://192.168.1.5:8080",
    "http://10.0.0.2",
    "http://100.101.1.2",
    "http://box.tail1234.ts.net",
    "http://172.20.0.1",
  ])("allows http on the private network %s, with a warning", (u) => {
    const r = checkServerUrl(u);
    expect(r.ok).toBe(true);
    expect(r.ok && r.warning).toMatch(/isn't encrypted/);
  });
  it.each(["http://cz.example.com", "", "ftp://x", "https://"])("rejects %j", (u) => {
    expect(checkServerUrl(u).ok).toBe(false);
  });
});

describe("isPrivateHost", () => {
  it.each([
    ["100.63.0.1", false],
    ["172.32.0.1", false],
    ["8.8.8.8", false],
    ["[::1]", true],
    ["printer.local", true],
  ])("%s → %s", (host, want) => {
    expect(isPrivateHost(host)).toBe(want);
  });
});
