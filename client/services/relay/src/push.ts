import { decode, encode } from "./b64.ts";

/**
 * What a kind of notification looks like. The server's list is notifydomain.Kinds; upstream.ts words each one.
 * A server newer than this relay may send one it doesn't know: that is delivered with neutral wording, not refused.
 */
const KIND = /^[a-z][a-z_-]{0,31}$/;

/** A push as the server signs it. Title and body come only when the owner turned private titles off. */
export type Push = { v: 1; handle: string; kind: string; id: string; badge: number; ts: number; title?: string; body?: string };

/** Protocol limits, shared with internal/infrastructure/push/relaypush/protocol.go. */
export const MAX_TOKEN = 512;
export const MAX_HANDLE = 1024;
export const MAX_BODY = 4096;
const MAX_TEXT = 512;
const MAX_SKEW_SECONDS = 300;
const FIELDS = ["badge", "handle", "id", "kind", "ts", "v"];
const WITH_TEXT = [...FIELDS, "body", "title"].sort().join();
const ID = /^[A-Za-z0-9_-]{0,64}$/;

/**
 * A server's id: base64url SHA-256 of its Ed25519 public key.
 * @internal Exported for its tests.
 */
export async function serverId(publicKey: Uint8Array<ArrayBuffer>): Promise<string> {
  return encode(new Uint8Array(await crypto.subtle.digest("SHA-256", publicKey)));
}

/** Checks the Ed25519 signature over the exact body; the signer's server id, or null. */
export async function verify(keyHeader: string | null, sigHeader: string | null, body: Uint8Array<ArrayBuffer>): Promise<string | null> {
  try {
    const pub = decode(keyHeader ?? "");
    const sig = decode(sigHeader ?? "");
    if (pub.length !== 32 || sig.length !== 64) return null;
    const key = await crypto.subtle.importKey("raw", pub, { name: "Ed25519" }, false, ["verify"]);
    return (await crypto.subtle.verify({ name: "Ed25519" }, key, sig, body)) ? serverId(pub) : null;
  } catch {
    return null;
  }
}

/** A title or body: a non-empty string of at most MAX_TEXT UTF-8 bytes, or absent. */
function text(t: unknown): boolean {
  return t === undefined || (typeof t === "string" && t !== "" && new TextEncoder().encode(t).length <= MAX_TEXT);
}

/**
 * Parses a push, or null when invalid or outside the time window. Any field beyond the protocol's is refused;
 * a title and body come together, and only when the owner chose to show them.
 */
export function parse(raw: Uint8Array, nowSeconds: number): Push | null {
  let p: Record<string, unknown>;
  try {
    p = JSON.parse(new TextDecoder().decode(raw)) as Record<string, unknown>;
  } catch {
    return null;
  }
  if (typeof p !== "object" || p === null || Array.isArray(p)) return null;
  const keys = Object.keys(p).sort().join();
  if (keys !== FIELDS.join() && keys !== WITH_TEXT) return null;
  const { v, handle, kind, id, badge, ts } = p;
  if (!text(p.title) || !text(p.body)) return null;
  if (v !== 1 || typeof handle !== "string" || handle.length > MAX_HANDLE) return null;
  if (typeof kind !== "string" || !KIND.test(kind)) return null;
  if (typeof id !== "string" || !ID.test(id) || !Number.isInteger(badge) || (badge as number) < 0 || (badge as number) > 99999) return null;
  if (!Number.isInteger(ts) || Math.abs(nowSeconds - (ts as number)) > MAX_SKEW_SECONDS) return null;
  return p as Push;
}
