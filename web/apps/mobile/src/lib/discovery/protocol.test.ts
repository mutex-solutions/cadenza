import { describe, expect, it } from "vitest";
import { server, wire } from "../../test/discovery";
import { MAX_ANNOUNCE_BYTES, PROTOCOL_VERSION, parseAnnounce } from "./protocol";

describe("protocol constants", () => {
  it("match the wire contract", () => {
    expect(PROTOCOL_VERSION).toBe(1);
    expect(MAX_ANNOUNCE_BYTES).toBe(2048);
  });
});

describe("parseAnnounce", () => {
  it("accepts a valid announce as an object or a JSON string", () => {
    expect(parseAnnounce(wire())).toEqual(server());
    expect(parseAnnounce(JSON.stringify(wire()))).toEqual(server());
    expect(
      parseAnnounce(wire({ server_id: "work", name: " Work ", mode: "public", url: "https://cadenza.work.example", version: "0.2.5" })),
    ).toEqual(server({ serverId: "work", name: "Work", mode: "public", url: "https://cadenza.work.example", version: "0.2.5" }));
  });

  it("trims the server id and url, ignores extra fields, and falls back to the host for a blank name", () => {
    expect(
      parseAnnounce(wire({ server_id: " home ", url: " http://192.168.1.5:7380 ", name: "  ", version: undefined, extra: "ignored" })),
    ).toEqual(server({ name: "192.168.1.5:7380", version: "" }));
  });

  it("rejects malformed input and anything that is not a version-1 announce", () => {
    const bad: unknown[] = [
      null,
      undefined,
      42,
      true,
      [],
      "not json",
      "null",
      "[]",
      JSON.stringify(wire()).slice(0, 10),
      wire({ cadenza: 0 }),
      wire({ cadenza: 2 }),
      wire({ cadenza: "1" }),
      wire({ cadenza: true }),
      wire({ type: "probe" }),
      wire({ type: undefined }),
      wire({ server_id: "  " }),
      wire({ server_id: 7 }),
      wire({ mode: undefined }),
      wire({ mode: "other" }),
      wire({ mode: "LOCAL" }),
    ];
    for (const raw of bad) expect(parseAnnounce(raw), JSON.stringify(raw)).toBeNull();
  });

  it("accepts a 2048-byte announce string and rejects one byte more", () => {
    const raw = JSON.stringify(wire());
    const atLimit = raw + " ".repeat(MAX_ANNOUNCE_BYTES - raw.length);
    expect(atLimit.length).toBe(MAX_ANNOUNCE_BYTES);
    expect(parseAnnounce(atLimit)).toEqual(server());
    expect(parseAnnounce(atLimit + " ")).toBeNull();
  });

  it("accepts only http/https URLs with a host and no userinfo", () => {
    for (const url of [
      "http://192.168.1.5:7380",
      "https://cadenza.example.com",
      "https://cadenza.example.com/base",
      "http://[::1]:53320",
      "HTTP://Cadenza.Example:7380",
    ]) {
      expect(parseAnnounce(wire({ url })), url).not.toBeNull();
    }
    for (const url of [
      "ftp://192.168.1.5",
      "file:///etc/passwd",
      "javascript:alert(1)",
      "not a url",
      "",
      "   ",
      "//192.168.1.5",
      "http://",
      "https:///path",
      "http://192.168.1.5:bad",
      "http://exa mple.com",
      "http://user@192.168.1.5:7380",
      "http://user:secret@192.168.1.5:7380",
      "http://@192.168.1.5:7380",
      "https://user@cadenza.example.com",
      undefined,
      42,
    ]) {
      expect(parseAnnounce(wire({ url })), String(url)).toBeNull();
    }
  });
});
