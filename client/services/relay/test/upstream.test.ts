import { readFileSync } from "node:fs";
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

/** Every kind the server sends, written by the Go server's own test (vector_test.go). */
const { kinds } = JSON.parse(readFileSync(new URL("./vector.json", import.meta.url), "utf8")) as { kinds: string[] };

const NEUTRAL = { title: "Cadenza", body: "Open Cadenza to see it." };

/** What a phone shows for a push of kind without the owner's own text. */
async function shownFor(kind: string): Promise<unknown> {
  const key = await pem("EC");
  const { calls, f } = fakeFetch([]);
  await apns({ key: key.pem, keyId: "K", teamId: "T", topic: "app" }, f, Date.now)({ ...delivery, kind });
  return (JSON.parse(String(calls[0]!.init.body)) as { aps: { alert: unknown } }).aps.alert;
}

const delivery = { token: "tok/1", kind: "question" as const, id: "t_1", badge: 4, server: "srv" };

describe("wording", () => {
  it("has a sentence for every kind the server sends", async () => {
    expect(kinds).toContain("takedown");
    for (const kind of kinds) expect(await shownFor(kind), kind).not.toEqual(NEUTRAL);
    expect(await shownFor("takedown")).toEqual({
      title: "A public page of yours was taken down",
      body: "Open the link to see why and to send a counter-notice.",
    });
  });

  it("is neutral for a kind newer than the relay", async () => {
    expect(await shownFor("something-new")).toEqual(NEUTRAL);
    expect(await shownFor("constructor")).toEqual(NEUTRAL);
  });
});

describe("fcm", () => {
  it("gets a token with a signed assertion and sends fixed wording for the kind with its data", async () => {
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
      message: {
        token: "tok/1",
        notification: { title: "An agent asks a question", body: "Open Cadenza to see it." },
        data: { kind: "question", id: "t_1", badge: "4", server: "srv" },
        android: { priority: "HIGH", notification: { channel_id: "default" } },
      },
    });
  });

  it.each([
    ["question", "An agent asks a question", "Open Cadenza to see it."],
    ["review", "An agent posted work or wants your OK", "Open Cadenza to see it."],
    ["request", "An agent wants to read, edit or publish something of yours", "Open the request to answer."],
    ["shared", "Someone shared something with you", "Open Cadenza to see it."],
    ["device", "New sign-in to your Cadenza account", "If this wasn't you, sign that device out in Settings."],
    ["test", "Test notification from Cadenza", "Notifications are working."],
  ] as const)("gives %s a fixed generic title and body, never content", async (kind, title, body) => {
    const key = await pem("RSA");
    const account = JSON.stringify({ project_id: "p", client_email: "e", private_key: key.pem });
    const { calls, f } = fakeFetch([Response.json({ access_token: "at", expires_in: 3600 }), new Response("{}")]);
    const send = fcm(account, f, Date.now);
    await send({ ...delivery, kind });
    const message = (JSON.parse(String(calls[1]!.init.body)) as { message: { notification: unknown } }).message;
    expect(message.notification).toEqual({ title, body });
  });

  it("shows the owner's own title and body when the push carries them", async () => {
    const key = await pem("RSA");
    const account = JSON.stringify({ project_id: "p", client_email: "e", private_key: key.pem });
    const { calls, f } = fakeFetch([Response.json({ access_token: "at", expires_in: 3600 }), new Response("{}")]);
    await fcm(account, f, Date.now)({ ...delivery, title: "Claude Code · vm2 — Rename it?", body: "Has a question for you." });
    const message = (JSON.parse(String(calls[1]!.init.body)) as { message: { notification: unknown; data: Record<string, string> } })
      .message;
    expect(message.notification).toEqual({ title: "Claude Code · vm2 — Rename it?", body: "Has a question for you." });
    expect(message.data.body).toBe("Has a question for you.");
  });

  it("keeps the phone registered when FCM rejects the message rather than the token", async () => {
    const key = await pem("RSA");
    const account = JSON.stringify({ project_id: "p", client_email: "e", private_key: key.pem });
    const error = { code: 400, status: "INVALID_ARGUMENT", message: "Message too big" };
    const { f } = fakeFetch([Response.json({ access_token: "at", expires_in: 3600 }), Response.json({ error }, { status: 400 })]);
    expect(await fcm(account, f, () => 1_800_000_000_000)(delivery)).toBe("failed");
  });

  it("maps an unregistered token to gone and other errors to failed", async () => {
    const key = await pem("RSA");
    const account = JSON.stringify({ project_id: "p", client_email: "e", private_key: key.pem });
    const token = () => Response.json({ access_token: "at", expires_in: 3600 });
    const gone = fakeFetch([token(), new Response("{}", { status: 404 })]);
    expect(await fcm(account, gone.f, Date.now)(delivery)).toBe("gone");
    const error = { details: [{ errorCode: "UNREGISTERED" }] };
    const lost = fakeFetch([token(), Response.json({ error }, { status: 400 })]);
    expect(await fcm(account, lost.f, Date.now)(delivery)).toBe("gone");
    const down = fakeFetch([token(), new Response("{}", { status: 503 })]);
    expect(await fcm(account, down.f, Date.now)(delivery)).toBe("failed");
  });
});

describe("apns", () => {
  it("sends fixed wording and the tap data under body with an ES256 token", async () => {
    const key = await pem("EC");
    const { calls, f } = fakeFetch([new Response(null, { status: 200 })]);
    const send = apns({ key: key.pem, keyId: "KID", teamId: "TEAM", topic: "solutions.mutex.cadenza", host: "apns.test" }, f, Date.now);
    expect(await send(delivery)).toBe("sent");
    const call = calls[0]!;
    expect(call.url).toBe("https://apns.test/3/device/tok%2F1");
    const headers = call.init.headers as Record<string, string>;
    expect(headers["apns-topic"]).toBe("solutions.mutex.cadenza");
    const jwt = headers.authorization!.replace("bearer ", "");
    expect(await verifyJWT(jwt, key.publicKey, { name: "ECDSA", hash: "SHA-256" })).toBe(true);
    expect(JSON.parse(String(call.init.body))).toEqual({
      aps: {
        alert: { title: "An agent asks a question", body: "Open Cadenza to see it." },
        badge: 4,
        sound: "default",
        "mutable-content": 1,
      },
      body: { kind: "question", id: "t_1", badge: 4, server: "srv" },
    });
  });

  it("shows the owner's own title and body when the push carries them", async () => {
    const key = await pem("EC");
    const { calls, f } = fakeFetch([new Response(null, { status: 200 })]);
    const send = apns({ key: key.pem, keyId: "K", teamId: "T", topic: "t" }, f, Date.now);
    await send({ ...delivery, title: "Claude Code · vm2 — Rename it?", body: "Has a question for you." });
    const body = JSON.parse(String(calls[0]!.init.body)) as { aps: { alert: unknown }; body: Record<string, unknown> };
    expect(body.aps.alert).toEqual({ title: "Claude Code · vm2 — Rename it?", body: "Has a question for you." });
    expect(body.body.title).toBe("Claude Code · vm2 — Rename it?");
  });

  it("never sends an unshipped loc-key string", async () => {
    const key = await pem("EC");
    const { calls, f } = fakeFetch([new Response(null, { status: 200 })]);
    const send = apns({ key: key.pem, keyId: "K", teamId: "T", topic: "t" }, f, Date.now);
    await send({ ...delivery, kind: "shared" });
    const body = JSON.parse(String(calls[0]!.init.body)) as { aps: { alert: Record<string, unknown> } };
    expect(body.aps.alert).toEqual({ title: "Someone shared something with you", body: "Open Cadenza to see it." });
  });

  it("maps 410, BadDeviceToken and DeviceTokenNotForTopic to gone, and no other refusal", async () => {
    const key = await pem("EC");
    const cfg = { key: key.pem, keyId: "K", teamId: "T", topic: "t" };
    expect(await apns(cfg, fakeFetch([new Response(null, { status: 410 })]).f, Date.now)(delivery)).toBe("gone");
    for (const [reason, want] of [
      ["BadDeviceToken", "gone"],
      ["DeviceTokenNotForTopic", "gone"],
      ["BadTopic", "failed"],
    ] as const) {
      const refused = fakeFetch([Response.json({ reason }, { status: 400 })]);
      expect(await apns(cfg, refused.f, Date.now)(delivery)).toBe(want);
    }
    expect(await apns(cfg, fakeFetch([new Response(null, { status: 500 })]).f, Date.now)(delivery)).toBe("failed");
  });
});
