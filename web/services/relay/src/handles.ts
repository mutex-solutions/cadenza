import { decode, encode, utf8 } from "./b64.ts";

/** What a handle seals: a phone's native push token, the server it is for, and its lifetime (Unix seconds). */
export type Sealed = { p: Platform; t: string; s: string; iat: number; exp: number };
export type Platform = "fcm" | "apns";

/** How long a handle works: 90 days (relaypush.HandleTTLSeconds). */
export const HANDLE_TTL_SECONDS = 90 * 24 * 60 * 60;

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

/** Opens a handle this relay made; null for anything else. */
export async function open(key: CryptoKey, handle: string): Promise<Sealed | null> {
  try {
    const raw = decode(handle);
    if (raw.length < 12 + 16) return null;
    const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: raw.slice(0, 12), additionalData: AAD }, key, raw.slice(12));
    const s = JSON.parse(new TextDecoder().decode(plain)) as Partial<Sealed>;
    const valid =
      (s.p === "fcm" || s.p === "apns") &&
      typeof s.t === "string" &&
      typeof s.s === "string" &&
      typeof s.iat === "number" &&
      Number.isInteger(s.iat) &&
      typeof s.exp === "number" &&
      Number.isInteger(s.exp) &&
      s.exp > s.iat;
    return valid ? (s as Sealed) : null;
  } catch {
    return null; // tampered, made with another key, or not base64url
  }
}
