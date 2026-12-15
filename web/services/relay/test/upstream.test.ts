import { describe, expect, it } from "vitest";
import { decode, utf8 } from "../src/b64.ts";
import { apns, fcm } from "../src/upstream.ts";

type Call = { url: string; init: RequestInit };

/** A fetch that records calls and answers from a list. */
function fakeFetch(answers: Response[]) {
  const calls: Call[] = [];
  const f = (url: string | URL | Request, init?: RequestInit) => {
    calls.push({ url: String(url), init: init ?? {} });
    return Promise.resolve(answers.shift() ?? new Response("{}", { status: 200 }));
  };
  return { calls, f: f as typeof fetch };
}

async function pem(alg: "RSA" | "EC"): Promise<{ pem: string; publicKey: CryptoKey }> {
  const params =
    alg === "RSA"
      ? { name: "RSASSA-PKCS1-v1_5", modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: "SHA-256" }
      : { name: "ECDSA", namedCurve: "P-256" };
  const pair = (await crypto.subtle.generateKey(params, true, ["sign", "verify"])) as CryptoKeyPair;
  const der = Buffer.from(await crypto.subtle.exportKey("pkcs8", pair.privateKey)).toString("base64");
  return { pem: `-----BEGIN PRIVATE KEY-----\n${der}\n-----END PRIVATE KEY-----\n`, publicKey: pair.publicKey };
}

async function verifyJWT(jwt: string, key: CryptoKey, algo: AlgorithmIdentifier | EcdsaParams): Promise<boolean> {
  const [h, c, s] = jwt.split(".");
  return crypto.subtle.verify(algo, key, decode(s!), utf8(`${h}.${c}`));
}

const delivery = { token: "tok/1", kind: "question" as const, id: "t_1", badge: 4, server: "srv" };

describe("fcm", () => {
  it("gets a token with a signed assertion and sends a data-only message", async () => {
    const key = await pem("RSA");
    const account = JSON.stringify({
      project_id: "cadenza",
      client_email: "relay@x.iam",
      private_key: key.pem,
      token_uri: "https://oauth/token",
    });
    const { calls, f } = fakeFetch([Response.json({ access_token: "at", expires_in: 3600 }), new Response("{}"), new Response("{}")]);
    const send = fcm(account, f, () => 1_800_000_000_000, "https://fcm");
    expect(await send(delivery)).toBe("sent");
    expect(await send(delivery)).toBe("sent");
    expect(calls.map((c) => c.url)).toEqual([
      "https://oauth/token",
      "https://fcm/v1/projects/cadenza/messages:send",
      "https://fcm/v1/projects/cadenza/messages:send",
    ]);
    const assertion = new URLSearchParams(String(calls[0]!.init.body)).get("assertion")!;
    expect(await verifyJWT(assertion, key.publicKey, { name: "RSASSA-PKCS1-v1_5" })).toBe(true);
    expect(JSON.parse(String(calls[1]!.init.body))).toEqual({
      message: { token: "tok/1", data: { kind: "question", id: "t_1", badge: "4", server: "srv" }, android: { priority: "HIGH" } },
    });
  });

  it("maps an unregistered token to gone and other errors to failed", async () => {
    const key = await pem("RSA");
    const account = JSON.stringify({ project_id: "p", client_email: "e", private_key: key.pem });
    const token = () => Response.json({ access_token: "at", expires_in: 3600 });
    const gone = fakeFetch([token(), new Response("{}", { status: 404 })]);
    expect(await fcm(account, gone.f, Date.now)(delivery)).toBe("gone");
    const down = fakeFetch([token(), new Response("{}", { status: 503 })]);
    expect(await fcm(account, down.f, Date.now)(delivery)).toBe("failed");
  });
});

describe("apns", () => {
  it("sends the kind as a localized alert with an ES256 token", async () => {
    const key = await pem("EC");
    const { calls, f } = fakeFetch([new Response(null, { status: 200 })]);
    const send = apns({ key: key.pem, keyId: "KID", teamId: "TEAM", topic: "dev.cadenza.app", host: "apns.test" }, f, Date.now);
    expect(await send(delivery)).toBe("sent");
    const call = calls[0]!;
    expect(call.url).toBe("https://apns.test/3/device/tok%2F1");
    const headers = call.init.headers as Record<string, string>;
    expect(headers["apns-topic"]).toBe("dev.cadenza.app");
    const jwt = headers.authorization!.replace("bearer ", "");
    expect(await verifyJWT(jwt, key.publicKey, { name: "ECDSA", hash: "SHA-256" })).toBe(true);
    expect(JSON.parse(String(call.init.body))).toEqual({
      aps: { alert: { "loc-key": "push.question" }, badge: 4, sound: "default", "mutable-content": 1 },
      kind: "question",
      id: "t_1",
      server: "srv",
    });
  });

  it("maps 410 and BadDeviceToken to gone", async () => {
    const key = await pem("EC");
    const cfg = { key: key.pem, keyId: "K", teamId: "T", topic: "t" };
    expect(await apns(cfg, fakeFetch([new Response(null, { status: 410 })]).f, Date.now)(delivery)).toBe("gone");
    const bad = fakeFetch([Response.json({ reason: "BadDeviceToken" }, { status: 400 })]);
    expect(await apns(cfg, bad.f, Date.now)(delivery)).toBe("gone");
    expect(await apns(cfg, fakeFetch([new Response(null, { status: 500 })]).f, Date.now)(delivery)).toBe("failed");
  });
});
