import { describe, expect, it, vi } from "vitest";
import { checkServerUrl } from "./url.ts";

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
  it("rejects words that are no address where the browser makes a host of them, as Chrome does", () => {
    vi.stubGlobal(
      "URL",
      class {
        protocol = "https:";
        hostname = "not%20a%20server";
        host = this.hostname;
        pathname = "/";
      },
    );
    try {
      expect(checkServerUrl("not a server")).toEqual({ ok: false, error: "That doesn't look like a web address." });
    } finally {
      vi.unstubAllGlobals();
    }
  });
  it.each(["http://[fd12:3456::5]:7380", "http://169.254.10.20:7380", "http://[fe80::1]:7380"])(
    "takes http from a server found on the network at %s",
    (u) => {
      expect(checkServerUrl(u)).toMatchObject({ ok: true, url: u });
    },
  );
});
