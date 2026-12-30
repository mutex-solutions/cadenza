import { describe, expect, it } from "vitest";
import { checkServerUrl } from "@cadenza/app-state";
import { server, wire } from "../../test/discovery";
import { MAX_ANNOUNCE_BYTES, MAX_NAME_LENGTH, MAX_SERVER_ID_LENGTH, MAX_URL_LENGTH, PROTOCOL_VERSION, parseAnnounce } from "./protocol";

describe("protocol constants", () => {
  it("match the wire contract", () => {
    expect(PROTOCOL_VERSION).toBe(1);
    expect(MAX_ANNOUNCE_BYTES).toBe(2048);
    expect(MAX_NAME_LENGTH).toBe(128);
  });
});

describe("parseAnnounce", () => {
  it("accepts a valid announce as an object or a JSON string", () => {
    expect(parseAnnounce(wire())).toEqual(server());
    expect(parseAnnounce(JSON.stringify(wire()))).toEqual(server());
    expect(parseAnnounce(wire({ server_id: "work", name: " Work ", mode: "public", url: "https://work.local", version: "0.2.5" }))).toEqual(
      server({ serverId: "work", name: "Work", mode: "public", url: "https://work.local", version: "0.2.5" }),
    );
  });

  it("trims the server id and url, ignores extra fields, and falls back to the host for a blank name", () => {
    expect(
      parseAnnounce(wire({ server_id: " home ", url: " http://192.168.1.5:7380 ", name: "  ", version: undefined, extra: "ignored" })),
    ).toEqual(server({ name: "192.168.1.5:7380", version: "" }));
  });

  it("keeps only the start of a very long version", () => {
    expect(parseAnnounce(wire({ version: "1".repeat(1000) }))?.version).toHaveLength(64);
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

  it("strips control and bidi-override characters and caps names at 128 characters", () => {
    const unsafe = String.fromCodePoint(0x0007, 0x202e, 0x2066);
    const unsafeTrail = String.fromCodePoint(0x202c, 0x200f);
    expect(parseAnnounce(wire({ name: `  Home${unsafe} Server${unsafeTrail}  ` }))?.name).toBe("Home Server");
    expect(parseAnnounce(wire({ name: String.fromCodePoint(0x0000, 0x202e, 0x2066, 0x20) }))?.name).toBe("192.168.1.5:7380");
    expect(parseAnnounce(wire({ name: "A".repeat(200) }))?.name).toBe("A".repeat(MAX_NAME_LENGTH));
    expect(parseAnnounce(wire({ name: "😀".repeat(130) }))?.name).toBe("😀".repeat(MAX_NAME_LENGTH));
    expect(parseAnnounce(wire({ name: `A${"🇻🇳".repeat(70)}` }))?.name).toBe(`A${"🇻🇳".repeat(63)}`);
  });

  it("refuses server ids over 128 characters and addresses over 512", () => {
    expect(parseAnnounce(wire({ server_id: "s".repeat(MAX_SERVER_ID_LENGTH) }))?.serverId).toHaveLength(MAX_SERVER_ID_LENGTH);
    expect(parseAnnounce(wire({ server_id: "s".repeat(MAX_SERVER_ID_LENGTH + 1) }))).toBeNull();
    const base = "http://192.168.1.5:7380/";
    expect(parseAnnounce(wire({ url: base + "a".repeat(MAX_URL_LENGTH - base.length) }))).not.toBeNull();
    expect(parseAnnounce(wire({ url: base + "a".repeat(MAX_URL_LENGTH - base.length + 1) }))).toBeNull();
  });

  it("accepts only http/https URLs on private, link-local or .local hosts with no userinfo", () => {
    for (const url of [
      "http://10.0.0.5:7380",
      "http://172.16.0.1:7380",
      "http://172.31.255.254:7380",
      "http://192.168.1.5:7380",
      "http://169.254.1.2:7380",
      "http://127.0.0.1:7380",
      "http://localhost:7380",
      "https://cadenza.local",
      "https://my-server.local:8443/base",
      "HTTP://Home.LOCAL:7380",
      "http://[::1]:53320",
      "http://[fd12:3456::1]:7380",
      "http://[fc00::1]:7380",
      "http://[fe80::1]:7380",
      "http://[::ffff:192.168.1.5]:7380",
    ]) {
      const found = parseAnnounce(wire({ url }));
      expect(found, url).not.toBeNull();
      // Choosing it must pass the same rule as typing it (one shared host rule).
      expect(checkServerUrl(found?.url ?? "").ok, url).toBe(true);
    }
    for (const url of [
      "https://cadenza.example.com",
      "https://cadenza.work.example",
      "http://8.8.8.8:7380",
      "http://172.15.0.1:7380",
      "http://172.32.0.1:7380",
      "http://192.169.1.1:7380",
      "http://169.253.1.1:7380",
      "http://100.64.0.1:7380",
      "http://evil.com:7380",
      "https://foo.local.attacker.com",
      "http://local",
      "http://.local",
      "http://foo..local",
      "http://foo.local.",
      "http://[2001:db8::1]:7380",
      "http://[fc::1]:7380",
      "http://[fec0::1]:7380",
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
      "https://user@cadenza.local",
      undefined,
      42,
    ]) {
      expect(parseAnnounce(wire({ url })), String(url)).toBeNull();
    }
  });
});
