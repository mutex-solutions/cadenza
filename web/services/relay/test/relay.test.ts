import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { decode, encode, utf8 } from "../src/b64.ts";
import { HANDLE_TTL_SECONDS, handleKey, open, seal } from "../src/handles.ts";
import { memoryLimiter } from "../src/limits.ts";
import { serverId } from "../src/push.ts";
import { handle, type Deps } from "../src/relay.ts";
import type { Delivery, Outcome } from "../src/upstream.ts";

/** The Go server's signed push (internal/infrastructure/push/relaypush/vector_test.go). */
const vector = JSON.parse(readFileSync(new URL("./vector.json", import.meta.url), "utf8")) as {
  handle_key: string;
  key: string;
  signature: string;
  body: string;
  now: number;
  expect: { p: string; t: string; s: string; iat: number; exp: number };
  push: { kind: string; id: string };
};

async function relay(opts: { outcome?: Outcome; now?: number; key?: string } = {}) {
  const sent: Delivery[] = [];
  const send = (d: Delivery) => (sent.push(d), Promise.resolve(opts.outcome ?? "sent"));
  const now = () => (opts.now ?? vector.now) * 1000;
  const deps: Deps = {
    key: await handleKey(opts.key ?? vector.handle_key),
    send: { fcm: send, apns: send },
    pushLimit: memoryLimiter(3, 60_000, now),
    handleLimit: memoryLimiter(2, 60_000, now),
    now,
  };
  const call = (path: string, body: string, headers: Record<string, string> = {}) =>
    handle(new Request(`http://relay${path}`, { method: "POST", body, headers }), deps);
  return { sent, call };
}

const vectorHeaders = { "cadenza-key": vector.key, "cadenza-signature": vector.signature };

describe("push", () => {
  it("accepts the Go server's signed push and forwards kind, id and badge only", async () => {
    const r = await relay();
    const res = await r.call("/v1/push", vector.body, vectorHeaders);
    expect(res.status).toBe(202);
    expect(r.sent).toEqual([{ token: vector.expect.t, kind: vector.push.kind, id: vector.push.id, badge: 2, server: vector.expect.s }]);
  });

  it("refuses a push that carries text, even when signed", async () => {
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const r = await relay();
    const h = await seal(await handleKey(vector.handle_key), {
      p: "fcm",
      t: "tok",
      s: await serverId(pub),
      iat: vector.now,
      exp: vector.now + HANDLE_TTL_SECONDS,
    });
    const signed = async (body: object) => {
      const raw = utf8(JSON.stringify(body));
      const sig = new Uint8Array(await crypto.subtle.sign({ name: "Ed25519" }, pair.privateKey, raw));
      return r.call("/v1/push", JSON.stringify(body), { "cadenza-key": encode(pub), "cadenza-signature": encode(sig) });
    };
    const base = { v: 1, handle: h, kind: "question", id: "t_1", badge: 0, ts: vector.now };
    expect((await signed({ ...base, title: "Claude Code — launch codes?" })).status).toBe(400);
    expect((await signed({ ...base, id: "launch codes?" })).status).toBe(400);
    expect((await signed({ ...base, kind: "anything" })).status).toBe(400);
    expect((await signed({ ...base, ts: vector.now - 3600 })).status).toBe(400);
    expect((await signed(base)).status).toBe(202);
    expect(r.sent).toHaveLength(1);
  });

  it("refuses bad signatures and handles made for another server", async () => {
    const r = await relay();
    const tampered = vector.body.replace('"badge":2', '"badge":3');
    expect((await r.call("/v1/push", tampered, vectorHeaders)).status).toBe(401);
    const other = await relay({ key: encode(new Uint8Array(32).fill(5)) });
    expect((await other.call("/v1/push", vector.body, vectorHeaders)).status).toBe(403);
    expect(r.sent).toHaveLength(0);
  });

  it("refuses an expired handle even when its push is signed", async () => {
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const r = await relay();
    const h = await seal(await handleKey(vector.handle_key), {
      p: "fcm",
      t: "tok",
      s: await serverId(pub),
      iat: vector.now - 100,
      exp: vector.now - 1,
    });
    const body = JSON.stringify({ v: 1, handle: h, kind: "question", id: "t_1", badge: 0, ts: vector.now });
    const raw = utf8(body);
    const sig = new Uint8Array(await crypto.subtle.sign({ name: "Ed25519" }, pair.privateKey, raw));
    const res = await r.call("/v1/push", body, { "cadenza-key": encode(pub), "cadenza-signature": encode(sig) });
    expect(res.status).toBe(403);
    expect(r.sent).toHaveLength(0);
  });

  it("answers 410 when Apple or Google says the token is gone, and rate limits", async () => {
    const gone = await relay({ outcome: "gone" });
    expect((await gone.call("/v1/push", vector.body, vectorHeaders)).status).toBe(410);
    const r = await relay();
    const codes = [];
    for (let i = 0; i < 4; i++) codes.push((await r.call("/v1/push", vector.body, vectorHeaders)).status);
    expect(codes).toEqual([202, 202, 202, 429]);
  });
});

describe("push limits", () => {
  it("limits each phone, however many handles and server keys point at it", async () => {
    const r = await relay();
    const relayKey = await handleKey(vector.handle_key);
    const codes = [];
    for (let i = 0; i < 6; i++) {
      // A new made-up server key and a fresh handle for the same phone each time.
      const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
      const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
      const h = await seal(relayKey, {
        p: "fcm",
        t: "victim-phone",
        s: await serverId(pub),
        iat: vector.now,
        exp: vector.now + HANDLE_TTL_SECONDS,
      });
      const raw = utf8(JSON.stringify({ v: 1, handle: h, kind: "question", id: "t_1", badge: 0, ts: vector.now }));
      const sig = new Uint8Array(await crypto.subtle.sign({ name: "Ed25519" }, pair.privateKey, raw));
      const res = await r.call("/v1/push", new TextDecoder().decode(raw), { "cadenza-key": encode(pub), "cadenza-signature": encode(sig) });
      codes.push(res.status);
    }
    expect(codes).toEqual([202, 202, 202, 429, 429, 429]);
  });
});

describe("handles", () => {
  it("seals a token for one server and only this relay can open it", async () => {
    const r = await relay();
    const server = vector.expect.s;
    const res = await r.call("/v1/handles", JSON.stringify({ platform: "apns", token: "native", server }));
    const { handle: h } = (await res.json()) as { handle: string };
    expect(h).not.toContain("native");
    expect(await open(await handleKey(vector.handle_key), h)).toEqual({
      p: "apns",
      t: "native",
      s: server,
      iat: vector.now,
      exp: vector.now + HANDLE_TTL_SECONDS,
    });
    expect(await open(await handleKey(encode(new Uint8Array(32))), h)).toBeNull();
    expect(decode(h).length).toBeGreaterThan(28);
  });

  it("checks the request and limits each client", async () => {
    const r = await relay();
    expect((await r.call("/v1/handles", JSON.stringify({ platform: "sms", token: "t", server: vector.expect.s }))).status).toBe(400);
    expect((await r.call("/v1/handles", JSON.stringify({ platform: "fcm", token: "t", server: "x" }))).status).toBe(400);
    expect((await r.call("/v1/handles", JSON.stringify({ platform: "fcm", token: "t", server: vector.expect.s }))).status).toBe(429);
  });
});
