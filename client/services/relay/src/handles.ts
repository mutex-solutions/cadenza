import { decode, encode, utf8 } from "./b64.ts";

/** What a handle seals: a phone's native push token, the server it is for, and its lifetime (Unix seconds). */
export type Sealed = { p: Platform; t: string; s: string; iat: number; exp: number };
export type Platform = "fcm" | "apns";

/** How long a handle works: 90 days (relaypush.HandleTTLSeconds). */
export const HANDLE_TTL_SECONDS = 90 * 24 * 60 * 60;

/**
 * When handles first carried a lifetime (2026-12-16 00:00 UTC). Handles
 * sealed before then have no iat/exp; they are treated as issued then so they
 * keep working until the migration window ends, then expire so apps register
 * a fresh handle.
 */
const LEGACY_HANDLE_ISSUED_AT = 1797379200;

const AAD = utf8("cadenza-relay-handle-v1");

/** Imports the relay's 32-byte sealing key (base64url). */
export async function handleKey(secret: string): Promise<CryptoKey> {
  const raw = decode(secret);
  if (raw.length !== 32) throw new Error("HANDLE_KEY must be 32 bytes, base64url");
  return crypto.subtle.importKey("raw", raw, "AES-GCM", false, ["encrypt", "decrypt"]);
}

/** Seals a token for one server: base64url(nonce || AES-256-GCM(JSON)). */
export async function seal(key: CryptoKey, s: Sealed): Promise<string> {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const ct = new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: AAD }, key, utf8(JSON.stringify(s))));
  const out = new Uint8Array(12 + ct.length);
  out.set(iv);
  out.set(ct, 12);
  return encode(out);
}

/** Opens a handle this relay made; null for anything else. Legacy handles without a lifetime get the migration window. */
export async function open(key: CryptoKey, handle: string): Promise<Sealed | null> {
  try {
    const raw = decode(handle);
    if (raw.length < 12 + 16) return null;
    const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: raw.slice(0, 12), additionalData: AAD }, key, raw.slice(12));
    const parsed = JSON.parse(new TextDecoder().decode(plain)) as Partial<Sealed>;
    const p = parsed.p;
    const t = parsed.t;
    const server = parsed.s;
    if ((p !== "fcm" && p !== "apns") || typeof t !== "string" || typeof server !== "string") return null;
    if (parsed.iat === undefined && parsed.exp === undefined) {
      return { p, t, s: server, iat: LEGACY_HANDLE_ISSUED_AT, exp: LEGACY_HANDLE_ISSUED_AT + HANDLE_TTL_SECONDS };
    }
    const iat = parsed.iat;
    const exp = parsed.exp;
    if (typeof iat !== "number" || !Number.isInteger(iat) || typeof exp !== "number" || !Number.isInteger(exp) || exp <= iat) {
      return null;
    }
    return { p, t, s: server, iat, exp };
  } catch {
    return null; // tampered, made with another key, or not base64url
  }
}
