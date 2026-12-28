import { encode, utf8 } from "./b64.ts";
import { HANDLE_TTL_SECONDS, open, seal, type Platform, type Sealed } from "./handles.ts";
import { MAX_BODY, MAX_HANDLE, MAX_TOKEN, parse, verify } from "./push.ts";
import type { Send } from "./upstream.ts";

/** A rate limiter, as Cloudflare's rate limiting binding provides. */
export type Limiter = { limit(o: { key: string }): Promise<{ success: boolean }> };

/** Everything the relay needs, so tests and the local runner can supply their own. */
export type Deps = {
  key: CryptoKey; // seals and opens handles
  send: Partial<Record<Platform, Send>>; // the platforms this relay is set up for
  pushLimit: Limiter; // per phone
  serverLimit: Limiter; // per server, over all its phones; much higher than pushLimit
  handleLimit: Limiter; // per client address
  now: () => number; // milliseconds
};

const SERVER_ID = /^[A-Za-z0-9_-]{43}$/;

function answer(status: number, body: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
}

/** A phone's rate-limit key: a hash of its platform and native token, never the token itself. */
async function phoneKey(s: Sealed): Promise<string> {
  return encode(new Uint8Array(await crypto.subtle.digest("SHA-256", utf8(`${s.p}:${s.t}`))));
}

/** Serves the relay's protocol (internal/infrastructure/push/relaypush/protocol.go). */
export async function handle(req: Request, d: Deps): Promise<Response> {
  const path = new URL(req.url).pathname;
  if (req.method === "POST" && path === "/v1/handles") return handles(req, d);
  if (req.method === "POST" && path === "/v1/push") return push(req, d);
  if (req.method === "GET" && path === "/")
    return new Response(
      'Cadenza push relay. It carries a title and text unless an owner chose "No names": https://github.com/mutex-solutions/cadenza\n',
    );
  return answer(404, { error: "not found" });
}

/** POST /v1/handles: an app seals its native push token for one server. */
async function handles(req: Request, d: Deps): Promise<Response> {
  const client = req.headers.get("cf-connecting-ip") ?? "local";
  if (!(await d.handleLimit.limit({ key: `h:${client}` })).success) return answer(429, { error: "too many requests" });
  const raw = await boundedBody(req, MAX_BODY);
  if (!raw) return answer(413, { error: "request too large" });
  const body = readJson(raw) as { platform?: string; token?: string; server?: string } | null;
  const platform = body?.platform as Platform | undefined;
  if (!platform || !d.send[platform])
    return answer(400, { error: "platform must be one this relay serves: " + Object.keys(d.send).join(", ") });
  if (typeof body?.token !== "string" || !body.token || utf8(body.token).length > MAX_TOKEN)
    return answer(400, { error: "token is required" });
  if (typeof body.server !== "string" || !SERVER_ID.test(body.server))
    return answer(400, { error: "server must be the server's relay id" });
  const iat = Math.floor(d.now() / 1000);
  const handle = await seal(d.key, { p: platform, t: body.token, s: body.server, iat, exp: iat + HANDLE_TTL_SECONDS });
  // Escaping or multi-byte tokens can seal past what push accepts; never issue a handle push would refuse.
  if (handle.length > MAX_HANDLE) return answer(400, { error: "token is too long" });
  return answer(200, { handle });
}

function readJson(raw: Uint8Array): unknown {
  try {
    return JSON.parse(new TextDecoder().decode(raw));
  } catch {
    return null;
  }
}

/** Reads at most limit bytes, cancelling an oversized body so an unauthenticated caller can't make the relay read it. */
async function boundedBody(req: Request, limit: number): Promise<Uint8Array<ArrayBuffer> | null> {
  const declared = req.headers.get("content-length");
  if (declared !== null) {
    const n = Number(declared);
    if (!Number.isFinite(n) || n < 0) return null;
    if (n > limit) {
      await req.body?.cancel().catch(() => undefined);
      return null;
    }
  }
  const reader = req.body?.getReader();
  if (!reader) return new Uint8Array();
  const chunks: Uint8Array<ArrayBuffer>[] = [];
  let total = 0;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      total += value.length;
      if (total > limit) {
        await reader.cancel().catch(() => undefined);
        return null;
      }
      chunks.push(value);
    }
  } finally {
    reader.releaseLock();
  }
  const body = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    body.set(chunk, offset);
    offset += chunk.length;
  }
  return body;
}

/** POST /v1/push: a server's signed signal, forwarded to Apple or Google. */
async function push(req: Request, d: Deps): Promise<Response> {
  const body = await boundedBody(req, MAX_BODY);
  if (!body) return answer(413, { error: "push too large" });
  const server = await verify(req.headers.get("cadenza-key"), req.headers.get("cadenza-signature"), body);
  if (!server) return answer(401, { error: "bad signature" });
  const now = Math.floor(d.now() / 1000);
  const p = parse(body, now);
  if (!p)
    return answer(400, {
      error: "bad push: only v, handle, kind, id, badge, ts and both of title and body are allowed, ts within 5 minutes",
    });
  const sealed = await open(d.key, p.handle);
  if (!sealed || sealed.s !== server) return answer(403, { error: "handle not made for this server" });
  if (sealed.exp <= now) return answer(410, { error: "handle expired" });
  const send = d.send[sealed.p];
  if (!send) return answer(400, { error: "platform not served" });
  // Per phone, not per handle: a phone has a handle for every server it uses, and new ones as they expire. The phone
  // comes first, so pushes over one phone's limit don't count towards its server's.
  if (!(await d.pushLimit.limit({ key: `t:${await phoneKey(sealed)}` })).success) return answer(429, { error: "rate limited" });
  if (!(await d.serverLimit.limit({ key: `s:${server}` })).success) return answer(429, { error: "rate limited" });
  const text = p.title !== undefined && p.body !== undefined ? { title: p.title, body: p.body } : {};
  const outcome = await send({ token: sealed.t, kind: p.kind, id: p.id, badge: p.badge, server, ...text });
  if (outcome === "gone") return answer(410, { error: "token unregistered" });
  return outcome === "sent" ? answer(202) : answer(502, { error: "push service failed" });
}
