import { describe, expect, it } from "vitest";
import { typedAddress } from "./typedAddress.ts";

describe("typedAddress", () => {
  it("reads a link, and keeps the scheme only when one was typed", () => {
    expect(typedAddress(" https://Work.example/p/retro ")).toEqual({ host: "work.example", server: "https://work.example", link: true });
    expect(typedAddress("192.168.1.20:7380/a/t_1")).toEqual({ host: "192.168.1.20:7380", server: "192.168.1.20:7380", link: true });
    expect(typedAddress("cadenza://open?url=http%3A%2F%2Fbox.lan%2Fs%2Fx")).toEqual({
      host: "box.lan",
      server: "http://box.lan",
      link: true,
    });
  });
  it("reads a server's address", () => {
    expect(typedAddress("cadenza.acme.dev")).toEqual({ host: "cadenza.acme.dev", server: "cadenza.acme.dev", link: false });
    expect(typedAddress("localhost:7380")).toEqual({ host: "localhost:7380", server: "localhost:7380", link: false });
    expect(typedAddress("http://nas/")).toEqual({ host: "nas", server: "http://nas", link: false });
  });
  it("leaves ordinary searches alone", () => {
    for (const q of [
      "",
      "checkout",
      "notes.md",
      "app.test.tsx",
      "v0.3.2",
      "0.3.2",
      "e.g. this",
      "client/apps/web",
      "fix: login",
      "https://",
      "https://github.com/acme/shop",
      "https://u:p@h.io",
      "ftp://h.io",
    ])
      expect(typedAddress(q), q).toBeNull();
  });
});
