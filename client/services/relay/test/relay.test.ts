import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { decode, encode, utf8 } from "../src/b64.ts";
import { HANDLE_TTL_SECONDS, handleKey, open, seal } from "../src/handles.ts";
import { memoryLimiter } from "../src/limits.ts";
import { MAX_BODY, MAX_HANDLE, MAX_TOKEN, serverId } from "../src/push.ts";
import { handle, type Deps } from "../src/relay.ts";
import type { Delivery, Outcome } from "../src/upstream.ts";

/** When legacy handles without iat/exp are treated as issued (2026-12-16 00:00 UTC). */
const LEGACY_HANDLE_ISSUED_AT = Date.UTC(2026, 11, 16) / 1000;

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
    serverLimit: memoryLimiter(8, 60_000, now),
    handleLimit: memoryLimiter(2, 60_000, now),
    now,
  };
  const call = (path: string, body: string, headers: Record<string, string> = {}) =>
    handle(new Request(`http://relay${path}`, { method: "POST", body, headers }), deps);
  return { sent, call, deps };
}

const vectorHeaders = { "cadenza-key": vector.key, "cadenza-signature": vector.signature };

async function signedPush(pair: CryptoKeyPair, pub: Uint8Array, handle: string, now: number) {
  const body = JSON.stringify({ v: 1, handle, kind: "question", id: "t_1", badge: 0, ts: now });
  const sig = new Uint8Array(await crypto.subtle.sign({ name: "Ed25519" }, pair.privateKey, utf8(body)));
  return { body, headers: { "cadenza-key": encode(pub), "cadenza-signature": encode(sig) } };
}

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
    expect((await signed({ ...base, body: "Has a question for you." })).status).toBe(400);
    expect((await signed({ ...base, title: "x", body: "y", text: "z" })).status).toBe(400);
    expect((await signed({ ...base, title: "", body: "y" })).status).toBe(400);
    expect((await signed({ ...base, title: "é".repeat(257), body: "y" })).status).toBe(400);
    expect((await signed({ ...base, id: "launch codes?" })).status).toBe(400);
    expect((await signed({ ...base, kind: "Launch codes?" })).status).toBe(400);
    expect((await signed({ ...base, ts: vector.now - 3600 })).status).toBe(400);
    expect((await signed(base)).status).toBe(202);
    expect(r.sent).toHaveLength(1);
    // A server newer than the relay: its new kind goes through instead of being lost.
    expect((await signed({ ...base, kind: "something-new" })).status).toBe(202);
    expect(r.sent[1]).toMatchObject({ kind: "something-new", id: "t_1" });
  });

  it("forwards a title and body when the owner lets notifications show more", async () => {
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const r = await relay();
    const server = await serverId(pub);
    const h = await seal(await handleKey(vector.handle_key), {
      p: "apns",
      t: "tok",
      s: server,
      iat: vector.now,
      exp: vector.now + HANDLE_TTL_SECONDS,
    });
    const title = "Claude Code · vm2 — Rename the billing table?";
    const body = JSON.stringify({
      v: 1,
      handle: h,
      kind: "question",
      id: "t_1",
      badge: 9,
      ts: vector.now,
      title,
      body: "Has a question for you.",
    });
    const sig = new Uint8Array(await crypto.subtle.sign({ name: "Ed25519" }, pair.privateKey, utf8(body)));
    const res = await r.call("/v1/push", body, { "cadenza-key": encode(pub), "cadenza-signature": encode(sig) });
    expect(res.status).toBe(202);
    expect(r.sent).toEqual([{ token: "tok", kind: "question", id: "t_1", badge: 9, server, title, body: "Has a question for you." }]);
  });

  it("refuses bad signatures and handles made for another server", async () => {
    const r = await relay();
    const tampered = vector.body.replace('"badge":2', '"badge":3');
    expect((await r.call("/v1/push", tampered, vectorHeaders)).status).toBe(401);
    const other = await relay({ key: encode(new Uint8Array(32).fill(5)) });
    expect((await other.call("/v1/push", vector.body, vectorHeaders)).status).toBe(403);
    expect(r.sent).toHaveLength(0);
  });

  it("answers 410 Gone for an expired handle even when its push is signed", async () => {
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
    expect(res.status).toBe(410);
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

describe("push body limit", () => {
  it("refuses an oversized Content-Length before reading the body", async () => {
    const r = await relay();
    let pulled = 0;
    const stream = new ReadableStream<Uint8Array>({
      pull(controller) {
        pulled++;
        controller.enqueue(new Uint8Array(MAX_BODY + 1));
        controller.close();
      },
    });
    const req = new Request("http://relay/v1/push", {
      method: "POST",
      body: stream,
      duplex: "half",
      headers: { "content-length": String(MAX_BODY + 1) },
    } as RequestInit);
    const res = await handle(req, r.deps);
    expect(res.status).toBe(413);
    expect(pulled).toBe(0);
  });

  it("stops reading a stream over the limit without Content-Length", async () => {
    const r = await relay();
    let pulled = 0;
    const totalChunks = 10;
    const chunk = new Uint8Array(1024);
    const stream = new ReadableStream<Uint8Array>({
      pull(controller) {
        if (pulled >= totalChunks) {
          controller.close();
          return;
        }
        pulled++;
        controller.enqueue(chunk);
      },
    });
    const req = new Request("http://relay/v1/push", { method: "POST", body: stream, duplex: "half" } as RequestInit);
    const res = await handle(req, r.deps);
    expect(res.status).toBe(413);
    expect(pulled).toBeLessThan(totalChunks);
  });
});

describe("handle body limit", () => {
  it("refuses a body no phone sends, without reading all of it", async () => {
    const r = await relay();
    let pulled = 0;
    const body = new ReadableStream<Uint8Array>({
      pull(controller) {
        if (++pulled > 100) controller.close();
        else controller.enqueue(new Uint8Array(1024).fill(32));
      },
    });
    const res = await handle(new Request("http://relay/v1/handles", { method: "POST", body, duplex: "half" } as RequestInit), r.deps);
    expect(res.status).toBe(413);
    expect(pulled).toBeLessThan(10);
  });

  it("takes the longest token however it is written, and refuses what is no JSON", async () => {
    const r = await relay();
    const server = await serverId(new Uint8Array(32));
    const token = "\\u0061".repeat(MAX_TOKEN);
    expect((await r.call("/v1/handles", `{"platform":"fcm","token":"${token}","server":"${server}"}`)).status).toBe(200);
    expect((await r.call("/v1/handles", "{")).status).toBe(400);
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

  it("gives each phone of one server its own limit, under a higher one for the server", async () => {
    const r = await relay();
    const relayKey = await handleKey(vector.handle_key);
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const server = await serverId(pub);
    const push = async (t: string) => {
      const h = await seal(relayKey, { p: "fcm", t, s: server, iat: vector.now, exp: vector.now + HANDLE_TTL_SECONDS });
      const { body, headers } = await signedPush(pair, pub, h, vector.now);
      return (await r.call("/v1/push", body, headers)).status;
    };
    const codes = [];
    for (let i = 0; i < 5; i++) codes.push(await push("busy-phone"));
    expect(codes).toEqual([202, 202, 202, 429, 429]);
    // More phones than one phone's limit all get theirs; the refused pushes above took nothing from the server's limit.
    const others = [];
    for (let i = 0; i < 6; i++) others.push(await push(`phone-${i}`));
    expect(others).toEqual([202, 202, 202, 202, 202, 429]);
  });
});

describe("handles", () => {
  async function sealRaw(key: CryptoKey, value: unknown): Promise<string> {
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const ct = new Uint8Array(
      await crypto.subtle.encrypt(
        { name: "AES-GCM", iv, additionalData: utf8("cadenza-relay-handle-v1") },
        key,
        utf8(JSON.stringify(value)),
      ),
    );
    const out = new Uint8Array(12 + ct.length);
    out.set(iv);
    out.set(ct, 12);
    return encode(out);
  }

  it("accepts legacy handles without a lifetime during the migration window, then expires them", async () => {
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const server = await serverId(pub);
    const relayKey = await handleKey(vector.handle_key);
    const legacy = await sealRaw(relayKey, { p: "fcm", t: "legacy", s: server });
    const expires = LEGACY_HANDLE_ISSUED_AT + HANDLE_TTL_SECONDS;
    expect(await open(relayKey, legacy)).toEqual({ p: "fcm", t: "legacy", s: server, iat: LEGACY_HANDLE_ISSUED_AT, exp: expires });

    const during = await relay({ now: vector.now });
    const req = await signedPush(pair, pub, legacy, vector.now);
    expect((await during.call("/v1/push", req.body, req.headers)).status).toBe(202);
    expect(during.sent).toHaveLength(1);

    const after = await relay({ now: expires });
    const old = await signedPush(pair, pub, legacy, expires);
    const expired = await after.call("/v1/push", old.body, old.headers);
    expect(expired.status).toBe(410);
    expect(after.sent).toHaveLength(0);
  });

  it("re-registers a legacy handle with a fresh lifetime once the old one expires", async () => {
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const server = await serverId(pub);
    const relayKey = await handleKey(vector.handle_key);
    const legacy = await sealRaw(relayKey, { p: "fcm", t: "legacy", s: server });
    const legacyExpires = LEGACY_HANDLE_ISSUED_AT + HANDLE_TTL_SECONDS;
    const r = await relay({ now: legacyExpires });

    const old = await signedPush(pair, pub, legacy, legacyExpires);
    expect((await r.call("/v1/push", old.body, old.headers)).status).toBe(410);

    const res = await r.call("/v1/handles", JSON.stringify({ platform: "fcm", token: "legacy", server }));
    expect(res.status).toBe(200);
    const { handle: fresh } = (await res.json()) as { handle: string };
    expect(await open(relayKey, fresh)).toEqual({
      p: "fcm",
      t: "legacy",
      s: server,
      iat: legacyExpires,
      exp: legacyExpires + HANDLE_TTL_SECONDS,
    });
    const next = await signedPush(pair, pub, fresh, legacyExpires);
    expect((await r.call("/v1/push", next.body, next.headers)).status).toBe(202);
  });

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

  it("registers and pushes a token at the maximum length", async () => {
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const server = await serverId(pub);
    const r = await relay();
    const token = "t".repeat(MAX_TOKEN);
    const res = await r.call("/v1/handles", JSON.stringify({ platform: "fcm", token, server }));
    expect(res.status).toBe(200);
    const { handle: h } = (await res.json()) as { handle: string };
    expect(h.length).toBeGreaterThan(512);
    expect(h.length).toBeLessThanOrEqual(MAX_HANDLE);
    const req = await signedPush(pair, pub, h, vector.now);
    const pushed = await r.call("/v1/push", req.body, req.headers);
    expect(pushed.status).toBe(202);
    expect(r.sent).toEqual([{ token, kind: "question", id: "t_1", badge: 0, server }]);
  });

  it("round-trips a 256-character token whose handle is over 512 characters", async () => {
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const server = await serverId(pub);
    const r = await relay();
    const token = "x".repeat(256);
    const res = await r.call("/v1/handles", JSON.stringify({ platform: "fcm", token, server }));
    expect(res.status).toBe(200);
    const { handle: h } = (await res.json()) as { handle: string };
    expect(h.length).toBeGreaterThan(512);
    const req = await signedPush(pair, pub, h, vector.now);
    const pushed = await r.call("/v1/push", req.body, req.headers);
    expect(pushed.status).toBe(202);
    expect(r.sent).toEqual([{ token, kind: "question", id: "t_1", badge: 0, server }]);
  });

  it("refuses tokens and handles over the maximum length", async () => {
    const pair = (await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"])) as CryptoKeyPair;
    const pub = new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey));
    const server = await serverId(pub);
    const r = await relay();
    const res = await r.call("/v1/handles", JSON.stringify({ platform: "fcm", token: "t".repeat(MAX_TOKEN + 1), server }));
    expect(res.status).toBe(400);
    const req = await signedPush(pair, pub, "h".repeat(MAX_HANDLE + 1), vector.now);
    const pushed = await r.call("/v1/push", req.body, req.headers);
    expect(pushed.status).toBe(400);
    expect(r.sent).toHaveLength(0);
  });

  it("checks the request and limits each client", async () => {
    const r = await relay();
    expect((await r.call("/v1/handles", JSON.stringify({ platform: "sms", token: "t", server: vector.expect.s }))).status).toBe(400);
    expect((await r.call("/v1/handles", JSON.stringify({ platform: "fcm", token: "t", server: "x" }))).status).toBe(400);
    expect((await r.call("/v1/handles", JSON.stringify({ platform: "fcm", token: "t", server: vector.expect.s }))).status).toBe(429);
  });
});
